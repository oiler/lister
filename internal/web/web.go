// Package web serves lister's pages.
package web

import (
	"context"
	"embed"
	"errors"
	"html/template"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"lister/internal/auth"
	"lister/internal/lists"
	"lister/internal/oauth"
)

//go:embed templates/*.html static/*
var files embed.FS

func init() {
	mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

var pages = template.Must(template.New("").Funcs(template.FuncMap{
	// lines joins tags for a data attribute; tags can't hold newlines.
	"lines": func(xs []string) string { return strings.Join(xs, "\n") },
	"svg":   inlineSVG,
	"foot":  foot,
	"sub":   func(a, b int) int { return a - b },
	"has":   func(xs []string, x string) bool { return slices.ContainsFunc(xs, func(y string) bool { return strings.EqualFold(x, y) }) },
	// An index row shows at most two tags, then how many more.
	"firstTags": func(t []string) []string { return t[:min(len(t), 2)] },
	"moreTags":  func(t []string) int { return max(len(t)-2, 0) },
}).ParseFS(files, "templates/*.html"))

// svgs holds the mark and wordmark, which pages draw inline, so they show
// without another request. scripts/mark.py writes them.
var svgs = map[string]template.HTML{"mark": loadSVG("mark"), "wordmark": loadSVG("wordmark")}

// loadSVG reads static/<name>.svg, drops its comment, and hides it from
// screen readers, since the element around it carries the name.
func loadSVG(name string) template.HTML {
	b, err := files.ReadFile("static/" + name + ".svg")
	if err != nil {
		panic(err)
	}
	s := strings.TrimSpace(string(b))
	for {
		i := strings.Index(s, "<!--")
		if i < 0 {
			break
		}
		j := strings.Index(s[i:], "-->")
		if j < 0 {
			panic("static/" + name + ".svg: unclosed comment")
		}
		s = s[:i] + s[i+j+3:]
	}
	if !strings.HasPrefix(s, "<svg") || len(s) < 5 || !strings.ContainsRune(" \t\r\n", rune(s[4])) {
		panic("static/" + name + ".svg: doesn't start with an <svg> tag")
	}
	s = `<svg aria-hidden="true" focusable="false" ` + s[5:]
	return template.HTML(s) // our own embedded file
}

// foot is the footer's data: the address, cut to 24 characters, in full
// as the link's title, and whether this is the Account page.
func foot(email string, here bool) map[string]any {
	short := email
	if r := []rune(email); len(r) > 24 {
		short = string(r[:24]) + "…"
	}
	return map[string]any{"Email": email, "Short": short, "Here": here}
}

func inlineSVG(name string) (template.HTML, error) {
	s, ok := svgs[name]
	if !ok {
		return "", errors.New("no inline svg " + name)
	}
	return s, nil
}

const (
	sessionCookie     = "lister_session"
	pendingCookie     = "lister_pending"
	deviceCookie      = "lister_device"
	MaxIPRequests     = 10            // sign-in requests per IP at once, refilling over ipRequestWindow
	ipRequestWindow   = 6 * time.Hour // so one IP sends at most 40 sign-in emails a day
	MaxIPCodeAttempts = 10            // code attempts per IP, refilling over auth.RequestTTL
	maxBodyBytes      = 16 << 10      // fits a 1,000-character item in JSON
	// MaxSiteWrongCodes is the site-wide brake: wrong codes from browsers
	// that aren't known devices, refilling over an hour.
	MaxSiteWrongCodes = 50
	brakeKey          = "site"
	// MaxUserWrites is the API writes one user makes at once, refilling over a
	// minute. Every write takes the one database connection.
	MaxUserWrites = 120
)

type Server struct {
	Auth  *auth.Service
	Lists *lists.Service
	OAuth *oauth.Service
	Dev   bool // turns off the Secure cookie flag and HSTS for http://localhost
	Log   *slog.Logger
	// ClientIPHeader names the header a trusted proxy sets to the client's
	// address, such as Fly-Client-IP. Set it only behind that proxy, since
	// anyone can send the header to a service that's reached directly.
	ClientIPHeader string
	// Ping reports whether the database answers, for the health check.
	Ping func(context.Context) error
	// CanonicalHost is the host every other host redirects to, such as
	// li.uselister.com. Empty turns the redirect off, as in dev mode.
	CanonicalHost string
	// LogKey keys the hashes of addresses in security events.
	LogKey []byte
	// SiteOrigin is the marketing site, such as https://uselister.com. Its
	// closing form posts an address to sign-in, the one cross-origin post
	// the app accepts. Empty accepts none.
	SiteOrigin string

	ipLimit       tokenBucket
	codeLimit     tokenBucket
	codeBrake     tokenBucket
	writeLimit    tokenBucket
	writeLog      tokenBucket // one write_limited event per user a minute
	registerLimit tokenBucket
	tokenLimit    tokenBucket
}

// img-src allows data: for the pen stroke's inline SVG backgrounds in app.css.
// A data: image can't run script or reach another host.
const csp = "default-src 'self'; img-src 'self' data:; frame-ancestors 'none'; form-action 'self'; base-uri 'none'; object-src 'none'"

// Handler returns the server's routes wrapped in security middleware.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", noListings(http.FileServerFS(files)))
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /signin", s.signinForm)
	mux.HandleFunc("POST /signin", s.signin)
	mux.HandleFunc("GET /signin/code", s.codeForm)
	mux.HandleFunc("POST /signin/code", s.signinCode)
	mux.HandleFunc("GET /signin/link", s.linkConfirm)
	mux.HandleFunc("POST /signin/link", s.signinLink)
	mux.HandleFunc("POST /signout", s.signout)
	mux.HandleFunc("POST /signout/all", s.signoutAll)
	mux.HandleFunc("GET /account/delete", s.deleteAccountForm)
	mux.HandleFunc("POST /account/delete", s.deleteAccount)
	mux.HandleFunc("GET /invites/stop", s.stopInvitesForm)
	mux.HandleFunc("POST /invites/stop", s.stopInvites)
	mux.HandleFunc("POST /invites/start", s.startInvites)
	mux.HandleFunc("POST /invites/on", s.invitesOn)
	mux.HandleFunc("POST /invites/off", s.invitesOff)
	mux.HandleFunc("GET /export", s.exportAll)
	mux.HandleFunc("GET /lists/new", s.newList)
	mux.HandleFunc("GET /lists/{list}", s.listPage)
	s.apiRoutes(mux)
	s.oauthRoutes(mux)

	// These take no cookies, so a cross-origin request can't act as a
	// signed-in browser, and browser-based MCP clients must reach them.
	cop := http.NewCrossOriginProtection()
	cop.AddInsecureBypassPattern("POST /oauth/register")
	cop.AddInsecureBypassPattern("POST /oauth/token")
	cop.AddInsecureBypassPattern("/mcp")
	return s.canonicalHost(s.headers(s.crossOrigin(cop, s.renewSession(mux))))
}

// crossOrigin applies cop to every request, except that POST /signin also
// accepts the marketing site. Sign-in takes no session, so a post from there
// can't act as anyone, and its limits still apply. Every other route keeps
// refusing the site, so a flaw there can't reach a signed-in browser.
func (s *Server) crossOrigin(cop *http.CrossOriginProtection, next http.Handler) http.Handler {
	all := cop.Handler(next)
	if s.SiteOrigin == "" {
		return all
	}
	site := http.NewCrossOriginProtection()
	if err := site.AddTrustedOrigin(s.SiteOrigin); err != nil {
		panic("web: SiteOrigin: " + err.Error()) // main validates it first
	}
	signin := site.Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/signin" {
			signin.ServeHTTP(w, r)
			return
		}
		all.ServeHTTP(w, r)
	})
}

// renewSession keeps a session alive while it's used: a signed-in GET, a
// page load or a poll, moves its expiry forward at most once a day and
// sends the cookie again with the new lifetime. POSTs skip it, so signing
// out never gets a fresh cookie in its response.
func (s *Server) renewSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && !strings.HasPrefix(r.URL.Path, "/static/") && r.URL.Path != "/healthz" {
			if token := s.cookie(r, sessionCookie); token != "" {
				renewed, err := s.Auth.RenewSession(r.Context(), token)
				if err != nil {
					s.Log.Error("renew session", "err", err)
				} else if renewed {
					s.setCookie(w, sessionCookie, token, auth.SessionTTL)
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// canonicalHost sends a request for any other host, such as uselister.fly.dev,
// to the same path on CanonicalHost. The health check is exempt, because
// the proxy calls the machine directly.
func (s *Server) canonicalHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.CanonicalHost == "" || strings.EqualFold(r.Host, s.CanonicalHost) || r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		http.Redirect(w, r, "https://"+s.CanonicalHost+r.URL.RequestURI(), http.StatusPermanentRedirect)
	})
}

// noListings answers 404 for a folder, so /static/ never lists its files.
// The file server redirects a folder without its slash to one with it.
func noListings(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		// Keeps the sign-in link token out of Referer headers.
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy", "accelerometer=(), camera=(), geolocation=(), gyroscope=(), magnetometer=(), microphone=(), payment=(), usb=()")
		if !s.Dev {
			h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		}
		limit := int64(maxBodyBytes)
		switch r.URL.Path {
		case "/mcp", "/api/lists/import":
			limit = maxAgentBodyBytes
		case "/api/lists/bulk":
			limit = maxBulkBodyBytes
		}
		if itemIDsRoute(r.URL.Path) {
			limit = maxItemIDsBodyBytes
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next.ServeHTTP(w, r)
	})
}

// itemIDsRoute reports whether path is /api/lists/{list}/delete-checked or
// /api/lists/{list}/trash/restore, whose bodies name up to a list's items.
func itemIDsRoute(path string) bool {
	p := strings.Split(path, "/")
	if len(p) < 5 || p[0] != "" || p[1] != "api" || p[2] != "lists" {
		return false
	}
	return (len(p) == 5 && p[4] == "delete-checked") || (len(p) == 6 && p[4] == "trash" && p[5] == "restore")
}

// healthz answers the proxy's health check without touching sessions.
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if s.Ping != nil {
		if err := s.Ping(r.Context()); err != nil {
			s.Log.Error("health check", "err", err)
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	io.WriteString(w, "ok\n")
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	q := indexQuery(r)
	v, err := s.Lists.View(r.Context(), actor(user), q)
	if err != nil {
		s.fail(w, err)
		return
	}
	filtered := q.Q != "" || q.Tag != ""
	clear := "/"
	if q.View != "" {
		clear += "?view=" + url.QueryEscape(q.View)
	}
	s.render(w, http.StatusOK, "home.html", map[string]any{
		"Email": user.Email, "Pinned": v.Pinned, "Lists": v.Own, "Shared": v.Shared, "Tags": v.Tags, "Tag": v.Tag, "ArchivedCount": v.Archived,
		"Q": q, "Filtered": filtered, "ClearHref": clear, "Views": views(q),
		"Empty": v.Pinned == nil && len(v.Own) == 0 && len(v.Shared) == 0,
	})
}

// indexQuery reads the index's filters from the URL. Unknown sorts and
// views fall back to the defaults.
func indexQuery(r *http.Request) lists.IndexQuery {
	p := r.URL.Query()
	q := lists.IndexQuery{Q: strings.TrimSpace(p.Get("q")), Tag: strings.TrimSpace(p.Get("tag"))}
	switch p.Get("sort") {
	case lists.SortName, lists.SortCreated:
		q.Sort = p.Get("sort")
	}
	switch p.Get("view") {
	case lists.ViewArchived, lists.ViewAll:
		q.View = p.Get("view")
	}
	return q
}

// viewLink is one entry in the index's view switcher.
type viewLink struct {
	Label, Href string
	Current     bool
}

// views returns the view switcher's links, keeping the other filters.
func views(q lists.IndexQuery) []viewLink {
	var out []viewLink
	for _, v := range []struct{ label, view string }{{"Active", lists.ViewMain}, {"Archived", lists.ViewArchived}, {"All", lists.ViewAll}} {
		p := url.Values{}
		if v.view != "" {
			p.Set("view", v.view)
		}
		if q.Q != "" {
			p.Set("q", q.Q)
		}
		if q.Tag != "" {
			p.Set("tag", q.Tag)
		}
		if q.Sort != "" {
			p.Set("sort", q.Sort)
		}
		href := "/"
		if len(p) > 0 {
			href += "?" + p.Encode()
		}
		out = append(out, viewLink{v.label, href, q.View == v.view})
	}
	return out
}

// newList sends the browser to a fresh list ID. Nothing is saved until the
// list gets a title or an item.
func (s *Server) newList(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/lists/"+lists.NewID(), http.StatusSeeOther)
}

// listPage sends the page shell. The browser loads the list from the API,
// and treats a list that doesn't exist yet as a new one.
func (s *Server) listPage(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	id := r.PathValue("list")
	if !lists.ValidID(id) {
		http.NotFound(w, r)
		return
	}
	// A list that doesn't exist yet, or that the user can't open, renders
	// plain; the browser shows the right state after it loads the list.
	christmas := false
	if l, err := s.Lists.Get(r.Context(), actor(user), id); err == nil {
		christmas = l.Options.Christmas
	}
	// Every tag the person uses, for the Tags dialog in Options. The page
	// works without them, so a failure only leaves the dialog shorter.
	tags, err := s.Lists.TagNames(r.Context(), actor(user))
	if err != nil {
		s.Log.Error("tag names", "err", err)
		tags = nil
	}
	s.render(w, http.StatusOK, "list.html", map[string]any{"ListID": id, "Christmas": christmas, "Email": user.Email, "Tags": tags})
}

func (s *Server) signinForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, http.StatusOK, "signin.html", map[string]any{})
}

func (s *Server) signin(w http.ResponseWriter, r *http.Request) {
	if !s.ipLimit.allow(s.clientIP(r), MaxIPRequests, ipRequestWindow) {
		s.event(r, "signin_ip_limited", "")
		s.render(w, http.StatusTooManyRequests, "signin.html", map[string]any{"Error": "Too many sign-in requests from this network. Try again in an hour."})
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Request too large.", http.StatusRequestEntityTooLarge)
		return
	}
	email := r.PostFormValue("email")
	id, err := s.Auth.RequestSignIn(r.Context(), email, s.cookie(r, deviceCookie))
	switch {
	case errors.Is(err, auth.ErrBadEmail):
		s.render(w, http.StatusBadRequest, "signin.html", map[string]any{"Error": "Enter a valid email address.", "Email": email})
		return
	case errors.Is(err, auth.ErrRateLimited):
		s.event(r, "signin_address_limited", normalized(email))
		s.render(w, http.StatusTooManyRequests, "signin.html", map[string]any{"Error": "Too many sign-in requests for this address. Try again later, or use the last email you got."})
		return
	case errors.Is(err, auth.ErrEmailBudget):
		s.event(r, "signin_budget_spent", normalized(email))
		s.render(w, http.StatusServiceUnavailable, "signin.html", map[string]any{"Error": "Lister has sent all the sign-in emails it can for today. Try again tomorrow."})
		return
	case err != nil:
		s.fail(w, err)
		return
	}
	s.setCookie(w, pendingCookie, id, auth.PendingTTL)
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
	p, err := s.Auth.Pending(r.Context(), c.Value)
	if errors.Is(err, auth.ErrInvalid) {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	if p.Used {
		s.render(w, http.StatusOK, "signin.html", map[string]any{"Error": "That sign-in was already used. To sign in here, request a new code.", "Email": p.Email})
		return
	}
	if !p.Open {
		s.render(w, http.StatusOK, "signin.html", map[string]any{"Error": "That code expired. Request a new one.", "Email": p.Email})
		return
	}
	// The error comes from a fixed list, never from the query string itself.
	s.render(w, http.StatusOK, "code.html", map[string]any{"Email": p.Email, "Error": codeErrors[r.URL.Query().Get("e")]})
}

var codeErrors = map[string]string{
	"wrong":  "That code didn't work. Check it, or request a new one.",
	"locked": "Codes are paused for this address after too many wrong tries. Use the link in the email instead.",
	"limit":  "Too many attempts. Try again in 15 minutes, or use the link in the email.",
	"brake":  "Codes are paused for a while after too many wrong tries across lister. Use the link in the email instead.",
}

func (s *Server) signinCode(w http.ResponseWriter, r *http.Request) {
	if !s.codeLimit.allow(s.clientIP(r), MaxIPCodeAttempts, auth.RequestTTL) {
		s.event(r, "code_ip_limited", "")
		http.Redirect(w, r, "/signin/code?e=limit", http.StatusSeeOther)
		return
	}
	c, err := r.Cookie(s.name(pendingCookie))
	if err != nil {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	// A missing request falls through to VerifyCode, which refuses it.
	p, err := s.Auth.Pending(r.Context(), c.Value)
	if err != nil && !errors.Is(err, auth.ErrInvalid) {
		s.fail(w, err)
		return
	}
	// Known devices skip the brake: an attacker can't start their requests.
	// A try takes a token up front, so tries sent together can't pass the
	// brake at once, and a right code gives it back.
	braked := p.Open && !p.Known
	if braked && !s.codeBrake.allow(brakeKey, MaxSiteWrongCodes, time.Hour) {
		s.event(r, "code_brake", p.Email)
		http.Redirect(w, r, "/signin/code?e=brake", http.StatusSeeOther)
		return
	}
	token, err := s.Auth.VerifyCode(r.Context(), c.Value, r.PostFormValue("code"))
	if braked && !errors.Is(err, auth.ErrInvalid) {
		s.codeBrake.giveBack(brakeKey, MaxSiteWrongCodes)
	}
	// Redirect on failure too, so a reload doesn't resubmit a wrong code and
	// use up the address's daily allowance.
	if errors.Is(err, auth.ErrCodesLocked) {
		s.event(r, "code_locked", p.Email)
		http.Redirect(w, r, "/signin/code?e=locked", http.StatusSeeOther)
		return
	}
	if errors.Is(err, auth.ErrInvalid) {
		if p.Open {
			s.event(r, "code_wrong", p.Email)
		}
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
		s.event(r, "link_invalid", "")
		s.render(w, http.StatusUnauthorized, "signin.html", map[string]any{"Error": "That sign-in link has expired or was already used. Request a new one."})
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.startSession(w, r, token)
}

// stopInvitesForm shows a button, because email scanners open links. The
// address is shown so the reader knows which one they're turning invites off for.
func (s *Server) stopInvitesForm(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("t")
	email, err := s.Lists.OptOutEmail(r.Context(), token)
	if errors.Is(err, lists.ErrNotFound) {
		s.render(w, http.StatusNotFound, "stop.html", map[string]any{"Error": "That link has expired. Invites are still on."})
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, http.StatusOK, "stop.html", map[string]any{"Token": token, "Email": email})
}

// stopInvites turns invites off for the token's address. It takes the token
// from the form, or from the query string for a mail app's one-click
// unsubscribe (RFC 8058), which posts to the List-Unsubscribe URL.
func (s *Server) stopInvites(w http.ResponseWriter, r *http.Request) {
	token := r.FormValue("t")
	email, err := s.Lists.BlockInvites(r.Context(), token)
	if errors.Is(err, lists.ErrNotFound) {
		s.render(w, http.StatusNotFound, "stop.html", map[string]any{"Error": "That link has expired. Invites are still on."})
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, http.StatusOK, "stop.html", map[string]any{"Done": true, "Email": email, "Token": token})
}

// startInvites undoes stopInvites, from the button on the page it shows.
func (s *Server) startInvites(w http.ResponseWriter, r *http.Request) {
	token := r.PostFormValue("t")
	email, err := s.Lists.OptOutEmail(r.Context(), token)
	if errors.Is(err, lists.ErrNotFound) {
		s.render(w, http.StatusNotFound, "stop.html", map[string]any{"Error": "That link has expired. Sign in and turn invites on from Account."})
		return
	}
	if err == nil {
		err = s.Lists.UnblockInvites(r.Context(), email)
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, http.StatusOK, "stop.html", map[string]any{"Started": true, "Email": email})
}

// invitesOff turns invites off for the signed-in person's address, for
// someone who no longer has an invite email's stop link.
func (s *Server) invitesOff(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	if err := s.Lists.BlockInvitesTo(r.Context(), user.Email); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/account", http.StatusSeeOther)
}

// invitesOn turns invites back on for the signed-in person's address.
func (s *Server) invitesOn(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	if err := s.Lists.UnblockInvites(r.Context(), user.Email); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/account", http.StatusSeeOther)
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

// signoutAll ends every session the user has and forgets their known
// devices, for a lost or shared device.
func (s *Server) signoutAll(w http.ResponseWriter, r *http.Request) {
	if user, ok := s.currentUser(r); ok {
		if err := s.Auth.SignOutEverywhere(r.Context(), user.ID); err != nil {
			s.fail(w, err)
			return
		}
		s.event(r, "signout_everywhere", user.Email)
	}
	s.setCookie(w, sessionCookie, "", -1)
	s.setCookie(w, deviceCookie, "", -1)
	http.Redirect(w, r, "/signin", http.StatusSeeOther)
}

// deleteAccountForm says what deleting the account removes, with a button.
func (s *Server) deleteAccountForm(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	owned, err := s.Lists.Index(r.Context(), actor(user))
	if err != nil {
		s.fail(w, err)
		return
	}
	shared, err := s.Lists.Shared(r.Context(), actor(user))
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, http.StatusOK, "delete.html", map[string]any{"Email": user.Email, "Owned": len(owned), "Shared": len(shared)})
}

func (s *Server) deleteAccount(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
		return
	}
	if err := s.Auth.DeleteAccount(r.Context(), user.ID); err != nil {
		s.fail(w, err)
		return
	}
	s.event(r, "account_deleted", user.Email)
	s.setCookie(w, sessionCookie, "", -1)
	s.setCookie(w, deviceCookie, "", -1)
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
	// The session works without a device cookie, so a failure here is logged.
	if u, err := s.Auth.SessionUser(r.Context(), token); err != nil {
		s.Log.Error("look up new session", "err", err)
	} else if device, err := s.Auth.AddDevice(r.Context(), u.Email, s.cookie(r, deviceCookie)); err != nil {
		s.Log.Error("add device", "err", err)
	} else {
		s.setCookie(w, deviceCookie, device, auth.DeviceTTL)
	}
	http.Redirect(w, r, s.returnPath(w, r), http.StatusSeeOther)
}

func (s *Server) currentUser(r *http.Request) (auth.User, bool) {
	c, err := r.Cookie(s.name(sessionCookie))
	if err != nil {
		return auth.User{}, false
	}
	u, err := s.Auth.SessionUser(r.Context(), c.Value)
	return u, err == nil
}

// cookie returns the named cookie's value, or empty.
func (s *Server) cookie(r *http.Request, base string) string {
	if c, err := r.Cookie(s.name(base)); err == nil {
		return c.Value
	}
	return ""
}

// normalized returns the address for a security event, or empty if it isn't one.
func normalized(email string) string {
	e, _ := auth.NormalizeEmail(email)
	return e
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
