// Package web serves lister's pages.
package web

import (
	"crypto/rand"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"sync"
	"time"

	"lister/internal/auth"
	"lister/internal/lists"
)

//go:embed templates/*.html static/*
var files embed.FS

func init() {
	mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

var pages = template.Must(template.ParseFS(files, "templates/*.html"))

const (
	sessionCookie     = "lister_session"
	pendingCookie     = "lister_pending"
	MaxIPRequests     = 20       // sign-in requests per IP per auth.RequestTTL window
	MaxIPCodeAttempts = 10       // code attempts per IP per auth.RequestTTL window
	maxBodyBytes      = 16 << 10 // fits a 1,000-character item in JSON
)

type Server struct {
	Auth  *auth.Service
	Lists *lists.Service
	Dev   bool // turns off the Secure cookie flag and HSTS for http://localhost
	Log   *slog.Logger

	ipLimit   fixedWindow
	codeLimit fixedWindow
}

// Handler returns the server's routes wrapped in security middleware.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.FileServerFS(files))
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /signin", s.signinForm)
	mux.HandleFunc("POST /signin", s.signin)
	mux.HandleFunc("GET /signin/code", s.codeForm)
	mux.HandleFunc("POST /signin/code", s.signinCode)
	mux.HandleFunc("GET /signin/link", s.linkConfirm)
	mux.HandleFunc("POST /signin/link", s.signinLink)
	mux.HandleFunc("POST /signout", s.signout)
	mux.HandleFunc("GET /lists/new", s.newList)
	mux.HandleFunc("GET /lists/{list}", s.listPage)
	s.apiRoutes(mux)

	return s.headers(http.NewCrossOriginProtection().Handler(mux))
}

func (s *Server) headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'; object-src 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		// Keeps the sign-in link token out of Referer headers.
		h.Set("Referrer-Policy", "no-referrer")
		if !s.Dev {
			h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		next.ServeHTTP(w, r)
	})
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	sums, err := s.Lists.Index(r.Context(), actor(user))
	if err != nil {
		s.fail(w, err)
		return
	}
	shared, err := s.Lists.Shared(r.Context(), actor(user))
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, http.StatusOK, "home.html", map[string]any{"Email": user.Email, "Lists": sums, "Shared": shared})
}

// newList sends the browser to a fresh list ID. Nothing is saved until the
// list gets a title or an item.
func (s *Server) newList(w http.ResponseWriter, r *http.Request) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		s.fail(w, err)
		return
	}
	b[6] = b[6]&0x0f | 0x40 // UUID version 4
	b[8] = b[8]&0x3f | 0x80 // RFC 9562 variant
	id := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
	http.Redirect(w, r, "/lists/"+id, http.StatusSeeOther)
}

// listPage sends the page shell. The browser loads the list from the API,
// and treats a list that doesn't exist yet as a new one.
func (s *Server) listPage(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.currentUser(r); !ok {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	id := r.PathValue("list")
	if !lists.ValidID(id) {
		http.NotFound(w, r)
		return
	}
	s.render(w, http.StatusOK, "list.html", map[string]any{"ListID": id})
}

func (s *Server) signinForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, http.StatusOK, "signin.html", map[string]any{})
}

func (s *Server) signin(w http.ResponseWriter, r *http.Request) {
	if !s.ipLimit.allow(clientIP(r), MaxIPRequests, auth.RequestTTL) {
		s.render(w, http.StatusTooManyRequests, "signin.html", map[string]any{"Error": "Too many sign-in requests. Try again in 15 minutes."})
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Request too large.", http.StatusRequestEntityTooLarge)
		return
	}
	email := r.PostFormValue("email")
	id, err := s.Auth.RequestSignIn(r.Context(), email)
	switch {
	case errors.Is(err, auth.ErrBadEmail):
		s.render(w, http.StatusBadRequest, "signin.html", map[string]any{"Error": "Enter a valid email address.", "Email": email})
		return
	case errors.Is(err, auth.ErrRateLimited):
		s.render(w, http.StatusTooManyRequests, "signin.html", map[string]any{"Error": "Too many sign-in requests. Try again in 15 minutes."})
		return
	case err != nil:
		s.fail(w, err)
		return
	}
	s.setCookie(w, pendingCookie, id, auth.RequestTTL)
	// Redirect so a phone that reloads the tab shows the code form again
	// instead of resubmitting the email and sending a second code.
	http.Redirect(w, r, "/signin/code", http.StatusSeeOther)
}

func (s *Server) codeForm(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(s.name(pendingCookie))
	if err != nil {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	email, err := s.Auth.RequestEmail(r.Context(), c.Value)
	if errors.Is(err, auth.ErrInvalid) {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	// The error comes from a fixed list, never from the query string itself.
	s.render(w, http.StatusOK, "code.html", map[string]any{"Email": email, "Error": codeErrors[r.URL.Query().Get("e")]})
}

var codeErrors = map[string]string{
	"wrong":  "That code didn't work. Check it, or request a new one.",
	"locked": "Codes are paused for this address after too many wrong tries. Use the link in the email instead.",
	"limit":  "Too many attempts. Try again in 15 minutes, or use the link in the email.",
}

func (s *Server) signinCode(w http.ResponseWriter, r *http.Request) {
	if !s.codeLimit.allow(clientIP(r), MaxIPCodeAttempts, auth.RequestTTL) {
		http.Redirect(w, r, "/signin/code?e=limit", http.StatusSeeOther)
		return
	}
	c, err := r.Cookie(s.name(pendingCookie))
	if err != nil {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	token, err := s.Auth.VerifyCode(r.Context(), c.Value, r.PostFormValue("code"))
	// Redirect on failure too, so a reload doesn't resubmit a wrong code and
	// use up the address's daily allowance.
	if errors.Is(err, auth.ErrCodesLocked) {
		http.Redirect(w, r, "/signin/code?e=locked", http.StatusSeeOther)
		return
	}
	if errors.Is(err, auth.ErrInvalid) {
		http.Redirect(w, r, "/signin/code?e=wrong", http.StatusSeeOther)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.startSession(w, r, token)
}

func (s *Server) linkConfirm(w http.ResponseWriter, r *http.Request) {
	// A GET only shows a button. Email scanners open links, so using the
	// token here would sign them in instead of the user. Naming the account
	// in full lets a user notice a link someone sent to sign them in to the
	// sender's account; anyone holding the token could sign in anyway.
	token := r.URL.Query().Get("t")
	email, err := s.Auth.LinkEmail(r.Context(), token)
	if errors.Is(err, auth.ErrInvalid) {
		s.render(w, http.StatusNotFound, "signin.html", map[string]any{"Error": "That sign-in link has expired or was already used. Request a new one."})
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, http.StatusOK, "link.html", map[string]any{"Token": token, "Account": email})
}

func (s *Server) signinLink(w http.ResponseWriter, r *http.Request) {
	token, err := s.Auth.VerifyLink(r.Context(), r.PostFormValue("t"))
	if errors.Is(err, auth.ErrInvalid) {
		s.render(w, http.StatusUnauthorized, "signin.html", map[string]any{"Error": "That sign-in link has expired or was already used. Request a new one."})
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.startSession(w, r, token)
}

func (s *Server) signout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(s.name(sessionCookie)); err == nil {
		if err := s.Auth.SignOut(r.Context(), c.Value); err != nil {
			s.fail(w, err)
			return
		}
	}
	s.setCookie(w, sessionCookie, "", -1)
	http.Redirect(w, r, "/signin", http.StatusSeeOther)
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, token string) {
	// The new session already exists, so a failed revoke is logged rather
	// than leaving the user signed out with an orphaned session.
	if c, err := r.Cookie(s.name(sessionCookie)); err == nil {
		if err := s.Auth.SignOut(r.Context(), c.Value); err != nil {
			s.Log.Error("revoke previous session", "err", err)
		}
	}
	s.setCookie(w, pendingCookie, "", -1)
	s.setCookie(w, sessionCookie, token, auth.SessionTTL)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) currentUser(r *http.Request) (auth.User, bool) {
	c, err := r.Cookie(s.name(sessionCookie))
	if err != nil {
		return auth.User{}, false
	}
	u, err := s.Auth.SessionUser(r.Context(), c.Value)
	return u, err == nil
}

// name adds the __Host- prefix outside dev mode, so the browser rejects the
// cookie unless it's Secure, host-only, and Path=/. Dev mode runs on plain
// http, where the prefix can't be used.
func (s *Server) name(base string) string {
	if s.Dev {
		return base
	}
	return "__Host-" + base
}

// setCookie sets a cookie; a negative maxAge deletes it.
func (s *Server) setCookie(w http.ResponseWriter, name, value string, maxAge time.Duration) {
	age := int(maxAge.Seconds())
	if maxAge < 0 {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{
		Name:     s.name(name),
		Value:    value,
		Path:     "/",
		MaxAge:   age,
		HttpOnly: true,
		Secure:   !s.Dev,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) render(w http.ResponseWriter, status int, page string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := pages.ExecuteTemplate(w, page, data); err != nil {
		s.Log.Error("render", "page", page, "err", err)
	}
}

// fail logs the error and returns a generic page, so details stay out of responses.
func (s *Server) fail(w http.ResponseWriter, err error) {
	s.Log.Error("request failed", "err", err)
	http.Error(w, "Something went wrong. Try again.", http.StatusInternalServerError)
}

// clientIP uses the connection's address. Behind a proxy this becomes the
// proxy's address; M6 must set it from a trusted header.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// fixedWindow counts events per key and forgets every key when the window
// ends, so memory stays bounded by one window's traffic.
type fixedWindow struct {
	mu     sync.Mutex
	start  time.Time
	counts map[string]int
}

func (f *fixedWindow) allow(key string, limit int, window time.Duration) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	if f.counts == nil || now.Sub(f.start) >= window {
		f.start = now
		f.counts = map[string]int{}
	}
	if f.counts[key] >= limit {
		return false
	}
	f.counts[key]++
	return true
}
