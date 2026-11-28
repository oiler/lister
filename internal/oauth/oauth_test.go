package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lister/internal/store"
)

var ctx = context.Background()

type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }
func newService(t *testing.T) (*Service, *clock) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, e := range []string{"ana@example.com", "bo@example.com"} {
		if _, err := db.Exec(`INSERT INTO users (email, created_at) VALUES (?, 0)`, e); err != nil {
			t.Fatal(err)
		}
	}
	c := &clock{time.Unix(1_800_000_000, 0)}
	return &Service{DB: db, Now: c.now}, c
}

const (
	verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk-and-some-more"
	claudeCB = "https://claude.ai/api/mcp/auth_callback"
)

func challenge(v string) string {
	sum := sha256.Sum256([]byte(v))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func register(t *testing.T, s *Service) Client {
	t.Helper()
	c, err := s.Register(ctx, "Claude", []string{claudeCB})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// connect runs the whole flow for user 1 and returns the tokens.
func connect(t *testing.T, s *Service, c Client) Tokens {
	t.Helper()
	code, err := s.IssueCode(ctx, c.ID, 1, claudeCB, challenge(verifier))
	if err != nil {
		t.Fatal(err)
	}
	tok, err := s.ExchangeCode(ctx, c.ID, code, claudeCB, verifier)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestRegisterValidates(t *testing.T) {
	s, _ := newService(t)
	good := [][]string{
		{claudeCB},
		{"http://localhost:33418/callback"},
		{"http://127.0.0.1/cb"},
	}
	for _, uris := range good {
		if _, err := s.Register(ctx, "App", uris); err != nil {
			t.Errorf("%v: %v", uris, err)
		}
	}
	bad := map[string][]string{
		"none":          {},
		"plain http":    {"http://example.com/cb"},
		"fragment":      {"https://example.com/cb#x"},
		"user info":     {"https://u:p@example.com/cb"},
		"relative":      {"/cb"},
		"custom scheme": {"javascript:alert(1)"},
		"too many":      {claudeCB, claudeCB + "2", claudeCB + "3", claudeCB + "4", claudeCB + "5", claudeCB + "6"},
		"too long":      {"https://example.com/" + strings.Repeat("a", 600)},
	}
	for name, uris := range bad {
		if _, err := s.Register(ctx, "App", uris); !errors.Is(err, ErrInvalidClient) {
			t.Errorf("%s: got %v, want ErrInvalidClient", name, err)
		}
	}
	for _, name := range []string{"bad\x00name", "rtl‮name", strings.Repeat("n", MaxClientName+1)} {
		if _, err := s.Register(ctx, name, []string{claudeCB}); !errors.Is(err, ErrInvalidClient) {
			t.Errorf("%q: got %v, want ErrInvalidClient", name, err)
		}
	}
	c, err := s.Register(ctx, "  ", []string{claudeCB})
	if err != nil || c.Name != "An unnamed app" {
		t.Fatalf("blank name: %+v %v", c, err)
	}
}

func TestRedirectMatch(t *testing.T) {
	c := Client{RedirectURIs: []string{claudeCB, "http://localhost:1234/callback"}}
	for uri, want := range map[string]bool{
		claudeCB:                          true,
		claudeCB + "/":                    false,
		"https://claude.ai/other":         false,
		"http://localhost:5555/callback":  true, // loopback ports vary (RFC 8252)
		"http://localhost:5555/other":     false,
		"http://127.0.0.1:1234/callback":  false,
		"https://localhost:1234/callback": false,
	} {
		if got := c.AllowsRedirect(uri); got != want {
			t.Errorf("%s: got %v, want %v", uri, got, want)
		}
	}
}

func TestCodeFlow(t *testing.T) {
	s, clk := newService(t)
	c := register(t, s)
	tok := connect(t, s, c)
	if !strings.HasPrefix(tok.Access, "lat_") || !strings.HasPrefix(tok.Refresh, "lrt_") || tok.ExpiresIn != int(AccessTTL.Seconds()) {
		t.Fatalf("tokens: %+v", tok)
	}
	u, exp, err := s.Verify(ctx, tok.Access)
	if err != nil || u.ID != 1 || u.Email != "ana@example.com" || !exp.Equal(clk.t.Add(AccessTTL)) {
		t.Fatalf("verify: %+v %v %v", u, exp, err)
	}
	clk.add(AccessTTL + time.Second)
	if _, _, err := s.Verify(ctx, tok.Access); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expired access token: %v", err)
	}
	if _, _, err := s.Verify(ctx, tok.Refresh); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("a refresh token works as an access token: %v", err)
	}
}

func TestExchangeRefusals(t *testing.T) {
	s, clk := newService(t)
	c := register(t, s)
	other, _ := s.Register(ctx, "Other", []string{claudeCB})
	issue := func() string {
		code, err := s.IssueCode(ctx, c.ID, 1, claudeCB, challenge(verifier))
		if err != nil {
			t.Fatal(err)
		}
		return code
	}
	cases := map[string]func(code string) error{
		"wrong verifier": func(code string) error {
			_, err := s.ExchangeCode(ctx, c.ID, code, claudeCB, verifier+"x")
			return err
		},
		"wrong client": func(code string) error {
			_, err := s.ExchangeCode(ctx, other.ID, code, claudeCB, verifier)
			return err
		},
		"wrong redirect": func(code string) error {
			_, err := s.ExchangeCode(ctx, c.ID, code, "https://claude.ai/elsewhere", verifier)
			return err
		},
		"expired": func(code string) error {
			clk.add(CodeTTL + time.Second)
			_, err := s.ExchangeCode(ctx, c.ID, code, claudeCB, verifier)
			return err
		},
		"unknown": func(string) error {
			_, err := s.ExchangeCode(ctx, c.ID, "nope", claudeCB, verifier)
			return err
		},
	}
	for name, try := range cases {
		code := issue()
		if err := try(code); !errors.Is(err, ErrInvalidGrant) {
			t.Errorf("%s: got %v, want ErrInvalidGrant", name, err)
		}
	}
	// A failed try still uses the code up, so it can't be guessed at.
	code := issue()
	s.ExchangeCode(ctx, c.ID, code, claudeCB, verifier+"x")
	if _, err := s.ExchangeCode(ctx, c.ID, code, claudeCB, verifier); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("code reused after a failed try: %v", err)
	}
}

func TestCodeReuseRevokesGrant(t *testing.T) {
	s, _ := newService(t)
	c := register(t, s)
	code, _ := s.IssueCode(ctx, c.ID, 1, claudeCB, challenge(verifier))
	tok, err := s.ExchangeCode(ctx, c.ID, code, claudeCB, verifier)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ExchangeCode(ctx, c.ID, code, claudeCB, verifier); !errors.Is(err, ErrCodeReused) || !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("got %v, want ErrCodeReused", err)
	}
	if _, _, err := s.Verify(ctx, tok.Access); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("grant survived a reused code: %v", err)
	}
}

func TestRefreshRotates(t *testing.T) {
	s, clk := newService(t)
	c := register(t, s)
	first := connect(t, s, c)
	clk.add(2 * time.Hour)
	second, err := s.Refresh(ctx, c.ID, first.Refresh)
	if err != nil {
		t.Fatal(err)
	}
	if second.Refresh == first.Refresh || second.Access == first.Access {
		t.Fatal("refresh didn't replace the tokens")
	}
	if _, _, err := s.Verify(ctx, second.Access); err != nil {
		t.Fatal(err)
	}
	other, _ := s.Register(ctx, "Other", []string{claudeCB})
	if _, err := s.Refresh(ctx, other.ID, second.Refresh); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("another client refreshed: %v", err)
	}
	// The replaced refresh token coming back after the grace means it
	// leaked: end the grant.
	clk.add(RefreshGrace)
	if _, err := s.Refresh(ctx, c.ID, first.Refresh); !errors.Is(err, ErrRefreshReused) || !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("got %v, want ErrRefreshReused", err)
	}
	if _, _, err := s.Verify(ctx, second.Access); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("grant survived a reused refresh token: %v", err)
	}
}

func TestRefreshExpires(t *testing.T) {
	s, clk := newService(t)
	c := register(t, s)
	tok := connect(t, s, c)
	clk.add(RefreshTTL + time.Second)
	if _, err := s.Refresh(ctx, c.ID, tok.Refresh); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("got %v, want ErrInvalidGrant", err)
	}
}

func TestGrantsAndRevoke(t *testing.T) {
	s, clk := newService(t)
	c := register(t, s)
	tok := connect(t, s, c)
	clk.add(10 * time.Minute)
	if _, _, err := s.Verify(ctx, tok.Access); err != nil {
		t.Fatal(err)
	}
	gs, err := s.Grants(ctx, 1)
	if err != nil || len(gs) != 1 || gs[0].ClientName != "Claude" || gs[0].LastUsedAt != clk.t.Unix() {
		t.Fatalf("grants: %+v %v", gs, err)
	}
	if others, _ := s.Grants(ctx, 2); len(others) != 0 {
		t.Fatalf("user 2 sees user 1's grants: %+v", others)
	}
	if err := s.Revoke(ctx, 2, gs[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("user 2 revoked user 1's grant: %v", err)
	}
	if err := s.Revoke(ctx, 1, gs[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Verify(ctx, tok.Access); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("revoked token works: %v", err)
	}
}

func TestUnusedClientsSwept(t *testing.T) {
	s, clk := newService(t)
	used := register(t, s)
	connect(t, s, used)
	unused := register(t, s)
	clk.add(ClientTTL + time.Second)
	register(t, s) // registering sweeps
	if _, err := s.Client(ctx, unused.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unused client kept: %v", err)
	}
	if _, err := s.Client(ctx, used.ID); err != nil {
		t.Fatalf("client with a grant swept: %v", err)
	}
}

func TestVerifyPKCE(t *testing.T) {
	for v, want := range map[string]bool{
		verifier:                 true,
		"short":                  false,
		strings.Repeat("a", 129): false,
		verifier[:42] + " ":      false,
	} {
		if got := validVerifier(v); got != want {
			t.Errorf("%q: got %v, want %v", v, got, want)
		}
	}
}

// A verifier outside RFC 7636's form is refused even when it matches its
// challenge, so a client can't weaken PKCE with a short one.
func TestExchangeRefusesMalformedVerifier(t *testing.T) {
	s, _ := newService(t)
	c := register(t, s)
	code, _ := s.IssueCode(ctx, c.ID, 1, claudeCB, challenge("short"))
	if _, err := s.ExchangeCode(ctx, c.ID, code, claudeCB, "short"); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("got %v, want ErrInvalidGrant", err)
	}
}

// A client whose grant was disconnected stays registered, so the app can
// connect again with the client ID it already holds.
func TestDisconnectedClientKept(t *testing.T) {
	s, clk := newService(t)
	c := register(t, s)
	connect(t, s, c)
	gs, _ := s.Grants(ctx, 1)
	if err := s.Revoke(ctx, 1, gs[0].ID); err != nil {
		t.Fatal(err)
	}
	clk.add(ClientTTL + time.Second)
	register(t, s) // registering sweeps
	if _, err := s.Client(ctx, c.ID); err != nil {
		t.Fatalf("disconnected client swept: %v", err)
	}
}

// Disconnecting stops a code issued before it, so it can't become a new grant.
func TestRevokeStopsPendingCodes(t *testing.T) {
	s, _ := newService(t)
	c := register(t, s)
	connect(t, s, c)
	code, _ := s.IssueCode(ctx, c.ID, 1, claudeCB, challenge(verifier))
	gs, _ := s.Grants(ctx, 1)
	if err := s.Revoke(ctx, 1, gs[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ExchangeCode(ctx, c.ID, code, claudeCB, verifier); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("pending code exchanged after disconnect: %v", err)
	}
}

// Connecting the same app again replaces the earlier connection.
func TestReconnectReplacesGrant(t *testing.T) {
	s, _ := newService(t)
	c := register(t, s)
	first := connect(t, s, c)
	connect(t, s, c)
	if gs, _ := s.Grants(ctx, 1); len(gs) != 1 {
		t.Fatalf("got %d grants, want 1", len(gs))
	}
	if _, err := s.Refresh(ctx, c.ID, first.Refresh); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("the replaced connection's refresh token works: %v", err)
	}
}

// A retried refresh right after a rotation, as after a dropped response, is
// refused without ending the connection.
func TestRefreshRetryGrace(t *testing.T) {
	s, clk := newService(t)
	c := register(t, s)
	first := connect(t, s, c)
	second, err := s.Refresh(ctx, c.ID, first.Refresh)
	if err != nil {
		t.Fatal(err)
	}
	clk.add(RefreshGrace - time.Second)
	if _, err := s.Refresh(ctx, c.ID, first.Refresh); !errors.Is(err, ErrInvalidGrant) || errors.Is(err, ErrRefreshReused) {
		t.Fatalf("retry within the grace: %v", err)
	}
	if _, err := s.Refresh(ctx, c.ID, second.Refresh); err != nil {
		t.Fatalf("grant ended by a retry within the grace: %v", err)
	}
}

func TestRegisterRefusesOddHosts(t *testing.T) {
	s, _ := newService(t)
	for _, u := range []string{"https://a.com,b/cb", "https://a.com;report-uri;/cb", "http://[::1]:5000/cb", "https://a'b.com/cb"} {
		if _, err := s.Register(ctx, "App", []string{u}); !errors.Is(err, ErrInvalidClient) {
			t.Errorf("%s: got %v, want ErrInvalidClient", u, err)
		}
	}
}
