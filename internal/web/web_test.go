package web

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"lister/internal/auth"
	"lister/internal/store"
)

type captureMailer struct{ last string }

func (m *captureMailer) Send(_ context.Context, _, _, body string) error {
	m.last = body
	return nil
}

var (
	codeRe = regexp.MustCompile(`code is (\d{6})`)
	linkRe = regexp.MustCompile(`/signin/link\?t=([A-Za-z0-9_-]+)`)
)

func newServer(t *testing.T) (*httptest.Server, *captureMailer) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	mail := &captureMailer{}
	srv := &Server{
		Auth: &auth.Service{DB: db, Mailer: mail, BaseURL: "http://test"},
		Dev:  true,
		Log:  slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, mail
}

func newClient(t *testing.T) *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar}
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
	if got := body(t, resp); !strings.Contains(got, "Signed in as ana@example.com") {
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
	if got := body(t, resp); !strings.Contains(got, "Signed in as ana@example.com") {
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
	for _, h := range []string{"Content-Security-Policy", "X-Content-Type-Options", "Referrer-Policy"} {
		if resp.Header.Get(h) == "" {
			t.Errorf("missing %s", h)
		}
	}
}
