// Package web serves lister's pages.
package web

import (
	"embed"
	"errors"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"lister/internal/auth"
)

//go:embed templates/*.html static/*
var files embed.FS

var pages = template.Must(template.ParseFS(files, "templates/*.html"))

const (
	sessionCookie = "lister_session"
	pendingCookie = "lister_pending"
	MaxIPRequests = 20 // sign-in requests per IP per auth.RequestTTL window
)

type Server struct {
	Auth *auth.Service
	Dev  bool // turns off the Secure cookie flag and HSTS for http://localhost
	Log  *slog.Logger

	ipLimit fixedWindow
}

// Handler returns the server's routes wrapped in security middleware.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.FileServerFS(files))
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /signin", s.signinForm)
	mux.HandleFunc("POST /signin", s.signin)
	mux.HandleFunc("POST /signin/code", s.signinCode)
	mux.HandleFunc("GET /signin/link", s.linkConfirm)
	mux.HandleFunc("POST /signin/link", s.signinLink)
	mux.HandleFunc("POST /signout", s.signout)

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
		next.ServeHTTP(w, r)
	})
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	s.render(w, http.StatusOK, "home.html", map[string]any{"Email": user.Email})
}

func (s *Server) signinForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, http.StatusOK, "signin.html", map[string]any{})
}

func (s *Server) signin(w http.ResponseWriter, r *http.Request) {
	if !s.ipLimit.allow(clientIP(r), MaxIPRequests, auth.RequestTTL) {
		s.render(w, http.StatusTooManyRequests, "signin.html", map[string]any{"Error": "Too many sign-in requests. Try again in 15 minutes."})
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
	s.render(w, http.StatusOK, "code.html", map[string]any{"Email": email})
}

func (s *Server) signinCode(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(pendingCookie)
	if err != nil {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	token, err := s.Auth.VerifyCode(r.Context(), c.Value, r.PostFormValue("code"))
	if errors.Is(err, auth.ErrInvalid) {
		s.render(w, http.StatusUnauthorized, "code.html", map[string]any{"Error": "That code didn't work. Check it, or request a new one."})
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
	// token here would sign them in instead of the user.
	s.render(w, http.StatusOK, "link.html", map[string]any{"Token": r.URL.Query().Get("t")})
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
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := s.Auth.SignOut(r.Context(), c.Value); err != nil {
			s.fail(w, err)
			return
		}
	}
	s.setCookie(w, sessionCookie, "", -1)
	http.Redirect(w, r, "/signin", http.StatusSeeOther)
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, token string) {
	s.setCookie(w, pendingCookie, "", -1)
	s.setCookie(w, sessionCookie, token, auth.SessionTTL)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) currentUser(r *http.Request) (auth.User, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return auth.User{}, false
	}
	u, err := s.Auth.SessionUser(r.Context(), c.Value)
	return u, err == nil
}

// setCookie sets a cookie; a negative maxAge deletes it.
func (s *Server) setCookie(w http.ResponseWriter, name, value string, maxAge time.Duration) {
	age := int(maxAge.Seconds())
	if maxAge < 0 {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{
		Name:     name,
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
