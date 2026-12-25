package web

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"lister/internal/auth"
	"lister/internal/lists"
	"lister/internal/oauth"
	"lister/internal/store"
)

type captureMailer struct {
	last    string
	headers map[string]string
}

func (m *captureMailer) Send(_ context.Context, e auth.Email) error {
	m.last = e.Body
	m.headers = e.Headers
	return nil
}

var (
	codeRe = regexp.MustCompile(`code is (\d{6})`)
	linkRe = regexp.MustCompile(`/signin/link\?t=([A-Za-z0-9_-]+)`)
)

func newServer(t *testing.T) (*httptest.Server, *captureMailer) {
	t.Helper()
	return newServerMode(t, true)
}

func newServerMode(t *testing.T, dev bool) (*httptest.Server, *captureMailer) {
	t.Helper()
	return newServerWith(t, dev, nil)
}

// newServerWith lets a test change the server before it starts.
func newServerWith(t *testing.T, dev bool, configure func(*Server, *sql.DB)) (*httptest.Server, *captureMailer) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	mail := &captureMailer{}
	srv := &Server{
		Auth:  &auth.Service{DB: db, Mailer: mail, BaseURL: "http://test"},
		Lists: &lists.Service{DB: db},
		OAuth: &oauth.Service{DB: db},
		Dev:   dev,
		Log:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	if configure != nil {
		configure(srv, db)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, mail
}

func newClient(t *testing.T) *http.Client {
	jar, _ := cookiejar.New(nil)
	// Tests never leave the test server, such as by following a redirect
	// to an OAuth client's real callback.
	return &http.Client{Jar: jar, CheckRedirect: func(r *http.Request, _ []*http.Request) error {
		if r.URL.Hostname() != "127.0.0.1" {
			return fmt.Errorf("test client redirected off the test server, to %s", r.URL)
		}
		return nil
	}}
}

func body(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}

func TestSignInWithCodeThenSignOut(t *testing.T) {
	ts, mail := newServer(t)
	c := newClient(t)

	resp, _ := c.PostForm(ts.URL+"/signin", url.Values{"email": {"ana@example.com"}})
	if got := body(t, resp); !strings.Contains(got, "Check your email") {
		t.Fatalf("after request: %s", got)
	}
	code := codeRe.FindStringSubmatch(mail.last)[1]

	resp, _ = c.PostForm(ts.URL+"/signin/code", url.Values{"code": {code}})
	if got := body(t, resp); !strings.Contains(got, `title="ana@example.com">Account: ana@example.com</a>`) {
		t.Fatalf("after code: %s", got)
	}

	resp, _ = c.PostForm(ts.URL+"/signout", nil)
	body(t, resp)
	resp, _ = c.Get(ts.URL + "/")
	if got := body(t, resp); !strings.Contains(got, "Sign in to lister") {
		t.Fatalf("after sign-out: %s", got)
	}
}

func TestLinkGetDoesNotConsumeToken(t *testing.T) {
	ts, mail := newServer(t)
	c := newClient(t)
	resp, _ := c.PostForm(ts.URL+"/signin", url.Values{"email": {"ana@example.com"}})
	body(t, resp)
	link := linkRe.FindStringSubmatch(mail.last)[1]

	// A scanner opens the link first.
	resp, _ = http.Get(ts.URL + "/signin/link?t=" + link)
	body(t, resp)

	other := newClient(t)
	resp, _ = other.PostForm(ts.URL+"/signin/link", url.Values{"t": {link}})
	if got := body(t, resp); !strings.Contains(got, `title="ana@example.com">Account: ana@example.com</a>`) {
		t.Fatalf("link after GET: %s", got)
	}
}

func TestCrossOriginPostRejected(t *testing.T) {
	ts, _ := newServer(t)
	req, _ := http.NewRequest("POST", ts.URL+"/signin", strings.NewReader("email=ana%40example.com"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("got %d, want 403", resp.StatusCode)
	}
}

// The marketing site's closing form may post an address to sign-in, and
// nowhere else; other sites still can't post to sign-in.
func TestSiteOriginPostsOnlyToSignIn(t *testing.T) {
	ts, mail := newServerWith(t, false, func(s *Server, _ *sql.DB) { s.SiteOrigin = "https://uselister.com" })
	post := func(path, origin string) int {
		t.Helper()
		req, _ := http.NewRequest("POST", ts.URL+path, strings.NewReader("email=ana%40example.com"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", origin)
		req.Header.Set("Sec-Fetch-Site", "same-site")
		resp, err := noRedirects(http.DefaultClient).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if got := post("/signin", "https://uselister.com"); got != http.StatusSeeOther || !strings.Contains(mail.last, "code is") {
		t.Fatalf("site to sign-in: %d, mail %q", got, mail.last)
	}
	for _, c := range []struct{ path, origin string }{
		{"/signin", "https://evil.example"},
		{"/signin", "https://li.uselister.com.evil.example"},
		{"/signout", "https://uselister.com"},
		{"/signin/code", "https://uselister.com"},
	} {
		if got := post(c.path, c.origin); got != http.StatusForbidden {
			t.Errorf("%s from %s: %d, want 403", c.path, c.origin, got)
		}
	}
}

func TestSessionCookieFlags(t *testing.T) {
	ts, mail := newServer(t)
	c := newClient(t)
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, _ := c.PostForm(ts.URL+"/signin", url.Values{"email": {"ana@example.com"}})
	body(t, resp)
	resp, _ = c.PostForm(ts.URL+"/signin/code", url.Values{"code": {codeRe.FindStringSubmatch(mail.last)[1]}})
	body(t, resp)
	for _, ck := range resp.Cookies() {
		if ck.Name == sessionCookie {
			if !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode {
				t.Fatalf("session cookie flags: %+v", ck)
			}
			return
		}
	}
	t.Fatal("no session cookie set")
}

func TestIPRateLimit(t *testing.T) {
	ts, _ := newServer(t)
	var last int
	for i := range MaxIPRequests + 1 {
		// Different emails, so only the IP limit applies.
		resp, _ := http.PostForm(ts.URL+"/signin", url.Values{"email": {strings.Repeat("a", i+1) + "@example.com"}})
		body(t, resp)
		last = resp.StatusCode
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("got %d, want 429", last)
	}
}

func TestSecurityHeaders(t *testing.T) {
	ts, _ := newServer(t)
	resp, _ := http.Get(ts.URL + "/signin")
	body(t, resp)
	for _, h := range []string{"Content-Security-Policy", "X-Content-Type-Options", "Referrer-Policy", "Permissions-Policy"} {
		if resp.Header.Get(h) == "" {
			t.Errorf("missing %s", h)
		}
	}
	// Scripts and styles stay on the site; only images may also be data: URLs.
	csp := resp.Header.Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self';", "img-src 'self' data:;", "object-src 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP lacks %q: %s", want, csp)
		}
	}
}

func noRedirect(c *http.Client) *http.Client {
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}

func TestCodeFormSurvivesReload(t *testing.T) {
	ts, _ := newServer(t)
	c := noRedirect(newClient(t))
	resp, _ := c.PostForm(ts.URL+"/signin", url.Values{"email": {"ana@example.com"}})
	body(t, resp)
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/signin/code" {
		t.Fatalf("got %d to %q, want 303 to /signin/code", resp.StatusCode, resp.Header.Get("Location"))
	}
	for range 2 { // a reload shows the same form
		resp, _ = c.Get(ts.URL + "/signin/code")
		if got := body(t, resp); !strings.Contains(got, "ana@example.com") {
			t.Fatalf("code page: %s", got)
		}
	}
}

func TestLinkPageNamesAccount(t *testing.T) {
	ts, mail := newServer(t)
	resp, _ := http.PostForm(ts.URL+"/signin", url.Values{"email": {"ana@example.com"}})
	body(t, resp)
	link := linkRe.FindStringSubmatch(mail.last)[1]
	resp, _ = http.Get(ts.URL + "/signin/link?t=" + link)
	if got := body(t, resp); !strings.Contains(got, "Sign in as ana@example.com") {
		t.Fatalf("link page: %s", got)
	}
	resp, _ = http.Get(ts.URL + "/signin/link?t=bogus")
	if got := body(t, resp); strings.Contains(got, `name="t"`) {
		t.Fatalf("bogus link shows a sign-in button: %s", got)
	}
}

func TestCodeIPRateLimit(t *testing.T) {
	ts, _ := newServer(t)
	c := noRedirect(&http.Client{})
	var last string
	for range MaxIPCodeAttempts + 1 {
		req, _ := http.NewRequest("POST", ts.URL+"/signin/code", strings.NewReader("code=000000"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "lister_pending", Value: "x"})
		resp, _ := c.Do(req)
		body(t, resp)
		last = resp.Header.Get("Location")
	}
	if last != "/signin/code?e=limit" {
		t.Fatalf("got redirect to %q, want the limit message", last)
	}
}

func TestNewSignInRevokesOldSession(t *testing.T) {
	ts, mail := newServer(t)
	c := newClient(t)
	signIn := func() {
		resp, _ := c.PostForm(ts.URL+"/signin", url.Values{"email": {"ana@example.com"}})
		body(t, resp)
		resp, _ = c.PostForm(ts.URL+"/signin/code", url.Values{"code": {codeRe.FindStringSubmatch(mail.last)[1]}})
		body(t, resp)
	}
	signIn()
	u, _ := url.Parse(ts.URL)
	old := c.Jar.Cookies(u)
	signIn()

	stale := newClient(t)
	stale.Jar.SetCookies(u, old)
	resp, _ := stale.Get(ts.URL + "/")
	if got := body(t, resp); !strings.Contains(got, "Sign in to lister") {
		t.Fatalf("old session still works: %s", got)
	}
}

func TestHostPrefixedCookiesOutsideDev(t *testing.T) {
	ts, _ := newServerMode(t, false)
	resp, _ := noRedirect(&http.Client{}).PostForm(ts.URL+"/signin", url.Values{"email": {"ana@example.com"}})
	body(t, resp)
	if sc := resp.Header.Get("Set-Cookie"); !strings.HasPrefix(sc, "__Host-lister_pending=") || !strings.Contains(sc, "Secure") {
		t.Fatalf("Set-Cookie: %s", sc)
	}
}

func TestRequestBodyLimit(t *testing.T) {
	ts, _ := newServer(t)
	form := "email=ana%40example.com&pad=" + strings.Repeat("x", 20<<10)
	resp, _ := http.Post(ts.URL+"/signin", "application/x-www-form-urlencoded", strings.NewReader(form))
	body(t, resp)
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusSeeOther {
		t.Fatalf("got %d for a 20 KB body", resp.StatusCode)
	}
}

func TestWrongCodeRedirectsToForm(t *testing.T) {
	ts, _ := newServer(t)
	c := noRedirect(newClient(t))
	resp, _ := c.PostForm(ts.URL+"/signin", url.Values{"email": {"ana@example.com"}})
	body(t, resp)
	resp, _ = c.PostForm(ts.URL+"/signin/code", url.Values{"code": {"abc"}})
	body(t, resp)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("got %d, want 303", resp.StatusCode)
	}
	resp, _ = c.Get(ts.URL + resp.Header.Get("Location"))
	if got := body(t, resp); !strings.Contains(got, "That code didn") {
		t.Fatalf("code page after wrong code: %s", got)
	}
}

func TestHostRedirect(t *testing.T) {
	ts, _ := newServerWith(t, false, func(s *Server, _ *sql.DB) {
		s.CanonicalHost = "li.example.com"
	})
	c := noRedirect(&http.Client{})
	resp, _ := c.Get(ts.URL + "/signin?x=1")
	body(t, resp)
	if resp.StatusCode != http.StatusPermanentRedirect || resp.Header.Get("Location") != "https://li.example.com/signin?x=1" {
		t.Fatalf("got %d to %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	resp, _ = c.Get(ts.URL + "/healthz")
	if got := body(t, resp); resp.StatusCode != http.StatusOK || got != "ok\n" {
		t.Fatalf("healthz: got %d %q", resp.StatusCode, got)
	}
	req, _ := http.NewRequest("GET", ts.URL+"/signin", nil)
	req.Host = "LI.example.com"
	resp, _ = c.Do(req)
	body(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("canonical host: got %d", resp.StatusCode)
	}
}

func TestStaticHasNoListings(t *testing.T) {
	ts, _ := newServer(t)
	for _, p := range []string{"/static/", "/static/xmas/", "/static/xmas", "/static/js/"} {
		resp, _ := http.Get(ts.URL + p)
		got := body(t, resp)
		if resp.StatusCode != http.StatusNotFound || strings.Contains(got, "href") {
			t.Errorf("%s: got %d %q", p, resp.StatusCode, got)
		}
	}
	resp, _ := http.Get(ts.URL + "/static/app.css")
	body(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("app.css: got %d", resp.StatusCode)
	}
}

// logTo sends the server's log to a buffer.
func logTo(buf *bytes.Buffer) func(*Server, *sql.DB) {
	return func(s *Server, _ *sql.DB) {
		s.Log = slog.New(slog.NewTextHandler(buf, nil))
		s.LogKey = []byte("test key")
	}
}

func TestSecurityEventsHashAddresses(t *testing.T) {
	var buf bytes.Buffer
	ts, _ := newServerWith(t, true, logTo(&buf))
	c := noRedirect(newClient(t))
	resp, _ := c.PostForm(ts.URL+"/signin", url.Values{"email": {"ana@example.com"}})
	body(t, resp)
	resp, _ = c.PostForm(ts.URL+"/signin/code", url.Values{"code": {"000000"}})
	body(t, resp)
	resp, _ = c.PostForm(ts.URL+"/signin/link", url.Values{"t": {"bogus"}})
	body(t, resp)
	log := buf.String()
	for _, want := range []string{"event=code_wrong", "event=link_invalid", "email=" + hashed([]byte("test key"), "ana@example.com")} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %q:\n%s", want, log)
		}
	}
	if strings.Contains(log, "ana@example.com") || strings.Contains(log, "127.0.0.1") {
		t.Fatalf("log holds a plain address:\n%s", log)
	}
}

func TestAPIErrorLogOmitsPath(t *testing.T) {
	var buf bytes.Buffer
	var db *sql.DB
	ts, mail := newServerWith(t, true, func(s *Server, d *sql.DB) {
		logTo(&buf)(s, d)
		db = d
	})
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	listURL := ts.URL + "/api/lists/0b9f4b3a-2d7c-4e8a-9a51-6f0c2b1d3e4f"
	body(t, send(t, c, "PUT", listURL, "application/json", `{"name":"x","create":true}`))
	// Sessions still check out, but writes to shares fail.
	if _, err := db.Exec(`DROP TABLE shares`); err != nil {
		t.Fatal(err)
	}
	resp := send(t, c, "DELETE", listURL+"/shares/secret%40example.com", "", "")
	body(t, resp)
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("got %d, want 500", resp.StatusCode)
	}
	if strings.Contains(buf.String(), "secret") || !strings.Contains(buf.String(), "{email}") {
		t.Fatalf("log:\n%s", buf.String())
	}
}

func TestWriteLimitPerUser(t *testing.T) {
	ts, mail := newServer(t)
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	listURL := ts.URL + "/api/lists/0b9f4b3a-2d7c-4e8a-9a51-6f0c2b1d3e4f"
	var last int
	for range MaxUserWrites + 1 {
		resp := send(t, c, "PUT", listURL, "application/json", `{"name":"x","create":true}`)
		body(t, resp)
		last = resp.StatusCode
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("got %d, want 429", last)
	}
	resp := send(t, c, "GET", listURL, "", "")
	body(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("read after the write limit: got %d", resp.StatusCode)
	}
	other := signInClient(t, ts.URL, mail, "bo@example.com")
	resp = send(t, other, "PUT", ts.URL+"/api/lists/1b9f4b3a-2d7c-4e8a-9a51-6f0c2b1d3e4f", "application/json", `{"name":"x","create":true}`)
	body(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("another user: got %d", resp.StatusCode)
	}
}

func TestWrongCodeBrake(t *testing.T) {
	var srv *Server
	ts, mail := newServerWith(t, true, func(s *Server, _ *sql.DB) { srv = s })
	known := signInClient(t, ts.URL, mail, "ana@example.com")
	for range MaxSiteWrongCodes {
		srv.codeBrake.allow(brakeKey, MaxSiteWrongCodes, time.Hour)
	}
	stranger := noRedirect(newClient(t))
	resp, _ := stranger.PostForm(ts.URL+"/signin", url.Values{"email": {"ana@example.com"}})
	body(t, resp)
	code := codeRe.FindStringSubmatch(mail.last)[1]
	resp, _ = stranger.PostForm(ts.URL+"/signin/code", url.Values{"code": {code}})
	body(t, resp)
	if loc := resp.Header.Get("Location"); loc != "/signin/code?e=brake" {
		t.Fatalf("unknown browser: redirect to %q, want the brake", loc)
	}
	// The browser that signed in before is a known device, so the brake doesn't apply.
	noRedirect(known)
	resp, _ = known.PostForm(ts.URL+"/signin", url.Values{"email": {"ana@example.com"}})
	body(t, resp)
	code = codeRe.FindStringSubmatch(mail.last)[1]
	resp, _ = known.PostForm(ts.URL+"/signin/code", url.Values{"code": {code}})
	body(t, resp)
	if loc := resp.Header.Get("Location"); loc != "/" {
		t.Fatalf("known device: redirect to %q, want /", loc)
	}
}

func TestExpiredCodeSaysSo(t *testing.T) {
	now := time.Now()
	ts, _ := newServerWith(t, true, func(s *Server, _ *sql.DB) {
		s.Auth.Now = func() time.Time { return now }
	})
	c := newClient(t)
	resp, _ := c.PostForm(ts.URL+"/signin", url.Values{"email": {"ana@example.com"}})
	body(t, resp)
	// The pending cookie outlives the request, so the page can say it expired.
	for _, ck := range resp.Request.Response.Cookies() {
		if ck.Name == pendingCookie && ck.MaxAge < int(auth.PendingTTL.Seconds()) {
			t.Fatalf("pending cookie lasts %ds", ck.MaxAge)
		}
	}
	now = now.Add(auth.RequestTTL + time.Minute)
	resp, _ = c.Get(ts.URL + "/signin/code")
	got := body(t, resp)
	if !strings.Contains(got, "That code expired") || !strings.Contains(got, `value="ana@example.com"`) {
		t.Fatalf("code page after expiry: %s", got)
	}
}

func TestSignOutEverywhereEndsOtherSessions(t *testing.T) {
	ts, mail := newServer(t)
	phone := signInClient(t, ts.URL, mail, "ana@example.com")
	laptop := signInClient(t, ts.URL, mail, "ana@example.com")
	resp, _ := laptop.PostForm(ts.URL+"/signout/all", nil)
	if got := body(t, resp); !strings.Contains(got, "Sign in to lister") {
		t.Fatalf("after sign-out everywhere: %s", got)
	}
	resp, _ = phone.Get(ts.URL + "/")
	if got := body(t, resp); !strings.Contains(got, "Sign in to lister") {
		t.Fatalf("other device still signed in: %s", got)
	}
}

func TestDeleteAccount(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	bo := signInClient(t, ts.URL, mail, "bo@example.com")
	for _, id := range []string{"0b9f4b3a-2d7c-4e8a-9a51-6f0c2b1d3e4f", "1b9f4b3a-2d7c-4e8a-9a51-6f0c2b1d3e4f"} {
		body(t, send(t, ana, "PUT", ts.URL+"/api/lists/"+id, "application/json", `{"name":"x","create":true}`))
	}
	body(t, send(t, ana, "POST", ts.URL+"/api/lists/0b9f4b3a-2d7c-4e8a-9a51-6f0c2b1d3e4f/shares", "application/json", `{"email":"bo@example.com"}`))

	resp, _ := ana.Get(ts.URL + "/account/delete")
	if got := body(t, resp); !strings.Contains(got, "your 2 lists") || strings.Contains(got, "shared with you") {
		t.Fatalf("confirm page: %s", got)
	}
	resp, _ = ana.PostForm(ts.URL+"/account/delete", nil)
	if got := body(t, resp); !strings.Contains(got, "Sign in to lister") {
		t.Fatalf("after delete: %s", got)
	}
	resp, _ = bo.Get(ts.URL + "/")
	if got := body(t, resp); strings.Contains(got, "Shared with you") {
		t.Fatalf("deleted owner's list still shared: %s", got)
	}
	resp, _ = http.Get(ts.URL + "/account/delete")
	body(t, resp)
	if resp.Request.URL.Path != "/signin" {
		t.Fatalf("signed out: landed on %s", resp.Request.URL.Path)
	}
}

func TestUsedCodePageSaysSo(t *testing.T) {
	ts, mail := newServer(t)
	laptop := newClient(t)
	resp, _ := laptop.PostForm(ts.URL+"/signin", url.Values{"email": {"ana@example.com"}})
	body(t, resp)
	link := linkRe.FindStringSubmatch(mail.last)[1]
	resp, _ = newClient(t).PostForm(ts.URL+"/signin/link", url.Values{"t": {link}})
	body(t, resp)
	resp, _ = laptop.Get(ts.URL + "/signin/code")
	if got := body(t, resp); !strings.Contains(got, "already used") || strings.Contains(got, "expired") {
		t.Fatalf("code page after the link was used: %s", got)
	}
}

func TestDeletePagePluralizes(t *testing.T) {
	ts, mail := newServer(t)
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	body(t, send(t, ana, "PUT", ts.URL+"/api/lists/0b9f4b3a-2d7c-4e8a-9a51-6f0c2b1d3e4f", "application/json", `{"name":"x","create":true}`))
	resp, _ := ana.Get(ts.URL + "/account/delete")
	if got := body(t, resp); !strings.Contains(got, "your 1 list and") || strings.Contains(got, "shared with you") {
		t.Fatalf("confirm page: %s", got)
	}
}

func TestWriteLimitLogsOncePerMinute(t *testing.T) {
	var buf bytes.Buffer
	ts, mail := newServerWith(t, true, logTo(&buf))
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	for range MaxUserWrites + 5 {
		body(t, send(t, c, "PUT", ts.URL+"/api/lists/0b9f4b3a-2d7c-4e8a-9a51-6f0c2b1d3e4f", "application/json", `{"name":"x","create":true}`))
	}
	if n := strings.Count(buf.String(), "event=write_limited"); n != 1 {
		t.Fatalf("%d write_limited lines, want 1", n)
	}
}

func TestRightCodeGivesBrakeTokenBack(t *testing.T) {
	var srv *Server
	ts, mail := newServerWith(t, true, func(s *Server, _ *sql.DB) { srv = s })
	for range MaxSiteWrongCodes - 1 {
		srv.codeBrake.allow(brakeKey, MaxSiteWrongCodes, time.Hour)
	}
	for i := range 2 { // one token left, and each right code gives it back
		c := noRedirect(newClient(t))
		resp, _ := c.PostForm(ts.URL+"/signin", url.Values{"email": {fmt.Sprintf("p%d@example.com", i)}})
		body(t, resp)
		resp, _ = c.PostForm(ts.URL+"/signin/code", url.Values{"code": {codeRe.FindStringSubmatch(mail.last)[1]}})
		body(t, resp)
		if loc := resp.Header.Get("Location"); loc != "/" {
			t.Fatalf("sign-in %d: redirect to %q, want /", i, loc)
		}
	}
}

func TestIndexViewsAndFilters(t *testing.T) {
	ts, mail := newServer(t)
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	for id, name := range map[string]string{listA: "Books", listB: "Packing"} {
		body(t, send(t, c, "PUT", ts.URL+"/api/lists/"+id, "application/json", `{"name":"`+name+`","create":true}`))
	}
	body(t, send(t, c, "POST", ts.URL+"/api/lists/bulk", "application/json", `{"ids":["`+listB+`"],"action":"archive"}`))
	body(t, send(t, c, "POST", ts.URL+"/api/lists/bulk", "application/json", `{"ids":["`+listA+`"],"action":"tag","tag":"home"}`))
	for u, want := range map[string][]string{
		"/":                 {"Books"},
		"/?view=archived":   {"Packing"},
		"/?view=all":        {"Books", "Packing"},
		"/?tag=HOME":        {"Books"},
		"/?view=all&q=pack": {"Packing"},
	} {
		page := body(t, send(t, c, "GET", ts.URL+u, "", ""))
		for _, name := range []string{"Books", "Packing"} {
			has := strings.Contains(page, ">"+name+"</span>")
			if has != slices.Contains(want, name) {
				t.Errorf("%s: %s shown = %v", u, name, has)
			}
		}
	}
	if page := body(t, send(t, c, "GET", ts.URL+"/?view=archived&q=zzz", "", "")); !strings.Contains(page, `href="/?view=archived">Clear filters`) {
		t.Errorf("clear link doesn't keep the view")
	}
}

func TestSessionCookieRenewsOnUse(t *testing.T) {
	var db *sql.DB
	ts, mail := newServerWith(t, true, func(_ *Server, d *sql.DB) { db = d })
	c := signInClient(t, ts.URL, mail, "ana@example.com")
	renewed := func(method string) bool {
		t.Helper()
		resp := send(t, c, method, ts.URL+"/api/lists", "", "")
		body(t, resp)
		for _, ck := range resp.Cookies() {
			if ck.Name == "lister_session" && ck.MaxAge == int(auth.SessionTTL.Seconds()) {
				return true
			}
		}
		return false
	}
	if renewed("GET") {
		t.Fatal("renewed a new session")
	}
	if _, err := db.Exec(`UPDATE sessions SET expires_at = expires_at - 2 * 86400`); err != nil {
		t.Fatal(err)
	}
	if renewed("POST") {
		t.Fatal("renewed on a POST")
	}
	if !renewed("GET") {
		t.Fatal("not renewed after two days")
	}
	if renewed("GET") {
		t.Fatal("renewed twice in a day")
	}
}

func TestItemIDsRoute(t *testing.T) {
	for path, want := range map[string]bool{
		"/api/lists/x/delete-checked":       true,
		"/api/lists/x/trash/restore":        true,
		"/api/lists/x/items/delete-checked": false,
		"/api/lists/x/y/trash/restore":      false,
		"/other/lists/x/delete-checked":     false,
	} {
		if got := itemIDsRoute(path); got != want {
			t.Errorf("%s: got %v, want %v", path, got, want)
		}
	}
}

// The signed-out pages show the wordmark; signed-in headers carry the
// wordmark and the mark, and app.css shows one. Each is inline and named for
// screen readers by the element around it.
func TestHeaderMark(t *testing.T) {
	ts, mail := newServer(t)
	got := body(t, send(t, newClient(t), "GET", ts.URL+"/signin", "", ""))
	if !strings.Contains(got, `<span class="wordmark" role="img" aria-label="lister"><svg aria-hidden="true" focusable="false" `) || strings.Contains(got, "<!--") {
		t.Fatalf("sign-in header: %s", got)
	}
	ana := signInClient(t, ts.URL, mail, "ana@example.com")
	home := body(t, send(t, ana, "GET", ts.URL+"/", "", ""))
	if !strings.Contains(home, `<a class="app-bar__home" href="/" aria-label="lister"><span class="wordmark"><svg aria-hidden="true"`) || !strings.Contains(home, `<span class="mark"><svg aria-hidden="true"`) {
		t.Fatalf("index header: %s", home)
	}
	for _, path := range []string{"/account", "/account/delete", "/lists/" + listA} {
		got := body(t, send(t, ana, "GET", ts.URL+path, "", ""))
		if !strings.Contains(got, `<a class="app-bar__back" id="back" href="/" aria-label="All lists"><span class="wordmark"><svg aria-hidden="true"`) {
			t.Fatalf("%s header: %s", path, got)
		}
	}
	list := body(t, send(t, ana, "GET", ts.URL+"/lists/"+listA, "", ""))
	if !strings.Contains(list, `<span class="mark"><svg`) {
		t.Fatalf("list header lacks the mark for narrow phones: %s", list)
	}
	if !strings.Contains(list, `<a class="list-head__back" id="list-back" href="/" aria-label="All lists"><span aria-hidden="true">←</span></a>`) {
		t.Fatalf("list page lacks the back arrow beside the title: %s", list)
	}
}

// The Account page replaces the Agents page, and every signed-in page ends
// with the footer that links to it (D143).
func TestAccountPageAndFooter(t *testing.T) {
	ts, mail := newServer(t)
	long := "someone.with.a.long.address@example.com"
	ana := signInClient(t, ts.URL, mail, long)
	account := body(t, send(t, ana, "GET", ts.URL+"/account", "", ""))
	for _, want := range []string{
		`<h1 class="account__email">` + long + `</h1>`,
		`id="import"`, `action="/export"`, `action="/invites/off"`, `action="/signout/all"`, `href="/account/delete"`,
		`aria-current="page">Account: someone.with.a.long.addr…</a>`,
	} {
		if !strings.Contains(account, want) {
			t.Errorf("account page lacks %s", want)
		}
	}
	for _, path := range []string{"/", "/lists/" + listA, "/account/delete"} {
		got := body(t, send(t, ana, "GET", ts.URL+path, "", ""))
		if !strings.Contains(got, `<a class="foot__account" href="/account" title="`+long+`">Account: someone.with.a.long.addr…</a>`) || !strings.Contains(got, `action="/signout"`) {
			t.Errorf("%s footer: %s", path, got)
		}
	}
	home := body(t, send(t, ana, "GET", ts.URL+"/", "", ""))
	if !strings.Contains(home, `<a href="https://uselister.com/privacy">Privacy</a>`) {
		t.Fatalf("footer lacks Privacy: %s", home)
	}
	if signin := body(t, send(t, newClient(t), "GET", ts.URL+"/signin", "", "")); !strings.Contains(signin, `<p class="signin__privacy"><a href="https://uselister.com/privacy">Privacy</a></p>`) {
		t.Fatalf("sign-in page lacks Privacy: %s", signin)
	}
	if strings.Contains(home, `action="/signout/all"`) || strings.Contains(home, `id="import-dialog"`) {
		t.Errorf("index still has account controls")
	}
	resp := send(t, noRedirect(ana), "GET", ts.URL+"/agents", "", "")
	body(t, resp)
	if resp.StatusCode != http.StatusMovedPermanently || resp.Header.Get("Location") != "/account" {
		t.Fatalf("/agents: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	resp = send(t, noRedirect(newClient(t)), "GET", ts.URL+"/account", "", "")
	body(t, resp)
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/signin" {
		t.Fatalf("signed out /account: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
}
