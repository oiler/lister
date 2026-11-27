package auth

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sync"
	"testing"
	"time"

	"lister/internal/store"
)

type captureMailer struct {
	mu   sync.Mutex
	last string
}

func (m *captureMailer) Send(_ context.Context, e Email) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.last = e.Body
	return nil
}

var (
	codeRe = regexp.MustCompile(`code is (\d{6})`)
	linkRe = regexp.MustCompile(`/signin/link\?t=([A-Za-z0-9_-]+)`)
)

type fixture struct {
	svc  *Service
	mail *captureMailer
	now  time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	f := &fixture{mail: &captureMailer{}, now: time.Unix(1_800_000_000, 0)}
	f.svc = &Service{DB: db, Mailer: f.mail, BaseURL: "http://test", Now: func() time.Time { return f.now }}
	return f
}

// request starts a sign-in and returns the request ID, code, and link token.
func (f *fixture) request(t *testing.T, email string) (id, code, link string) {
	t.Helper()
	id, err := f.svc.RequestSignIn(context.Background(), email)
	if err != nil {
		t.Fatal(err)
	}
	return id, codeRe.FindStringSubmatch(f.mail.last)[1], linkRe.FindStringSubmatch(f.mail.last)[1]
}

func wrongCode(code string) string {
	if code == "000000" {
		return "111111"
	}
	return "000000"
}

func TestCodeSignsIn(t *testing.T) {
	f := newFixture(t)
	id, code, _ := f.request(t, "Ana@Example.com")
	tok, err := f.svc.VerifyCode(context.Background(), id, code)
	if err != nil {
		t.Fatal(err)
	}
	u, err := f.svc.SessionUser(context.Background(), tok)
	if err != nil || u.Email != "ana@example.com" {
		t.Fatalf("got %+v, %v", u, err)
	}
}

func TestCodeLocksAfterMaxAttempts(t *testing.T) {
	f := newFixture(t)
	id, code, _ := f.request(t, "a@example.com")
	for range MaxCodeAttempts {
		if _, err := f.svc.VerifyCode(context.Background(), id, wrongCode(code)); !errors.Is(err, ErrInvalid) {
			t.Fatalf("wrong code: got %v", err)
		}
	}
	if _, err := f.svc.VerifyCode(context.Background(), id, code); !errors.Is(err, ErrInvalid) {
		t.Fatalf("right code after lockout: got %v, want ErrInvalid", err)
	}
}

func TestRequestExpires(t *testing.T) {
	f := newFixture(t)
	id, code, _ := f.request(t, "a@example.com")
	_, _, link := f.request(t, "a@example.com")
	f.now = f.now.Add(RequestTTL)
	if _, err := f.svc.VerifyCode(context.Background(), id, code); !errors.Is(err, ErrInvalid) {
		t.Fatalf("code: got %v, want ErrInvalid", err)
	}
	if _, err := f.svc.VerifyLink(context.Background(), link); !errors.Is(err, ErrInvalid) {
		t.Fatalf("link: got %v, want ErrInvalid", err)
	}
}

func TestRequestIsSingleUse(t *testing.T) {
	f := newFixture(t)
	id, code, link := f.request(t, "a@example.com")
	if _, err := f.svc.VerifyLink(context.Background(), link); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.VerifyLink(context.Background(), link); !errors.Is(err, ErrInvalid) {
		t.Fatalf("link reuse: got %v", err)
	}
	if _, err := f.svc.VerifyCode(context.Background(), id, code); !errors.Is(err, ErrInvalid) {
		t.Fatalf("code after link: got %v", err)
	}
}

func (f *fixture) signIn(t *testing.T) string {
	t.Helper()
	id, code, _ := f.request(t, "a@example.com")
	tok, err := f.svc.VerifyCode(context.Background(), id, code)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestSignOutEndsSession(t *testing.T) {
	f := newFixture(t)
	tok := f.signIn(t)
	if err := f.svc.SignOut(context.Background(), tok); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SessionUser(context.Background(), tok); !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v, want ErrInvalid", err)
	}
}

func TestSessionExpires(t *testing.T) {
	f := newFixture(t)
	tok := f.signIn(t)
	f.now = f.now.Add(SessionTTL)
	if _, err := f.svc.SessionUser(context.Background(), tok); !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v, want ErrInvalid", err)
	}
}

func TestEmailRateLimit(t *testing.T) {
	f := newFixture(t)
	for range MaxEmailRequests {
		f.request(t, "a@example.com")
	}
	if _, err := f.svc.RequestSignIn(context.Background(), "a@example.com"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("got %v, want ErrRateLimited", err)
	}
	f.now = f.now.Add(RequestTTL)
	f.request(t, "a@example.com")
}

func TestNormalizeEmailRejects(t *testing.T) {
	for _, in := range []string{"", "nope", "Ana <ana@example.com>", "a@example.com\r\nBcc: x@example.com",
		"\u202eabc@evil.com", "a\u200bb@evil.com", "élodie@example.com"} {
		if _, err := NormalizeEmail(in); !errors.Is(err, ErrBadEmail) {
			t.Errorf("%q: got %v, want ErrBadEmail", in, err)
		}
	}
}

func TestEmailRateLimitHoldsUnderConcurrency(t *testing.T) {
	f := newFixture(t)
	var mu sync.Mutex
	ok := 0
	var wg sync.WaitGroup
	for range 30 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := f.svc.RequestSignIn(context.Background(), "a@example.com"); err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ok > MaxEmailRequests {
		t.Fatalf("%d requests succeeded, limit is %d", ok, MaxEmailRequests)
	}
}

func TestFailedCodesCappedPerEmail(t *testing.T) {
	f := newFixture(t)
	for failed := 0; failed < MaxFailedCodesPerDay; {
		id, code, _ := f.request(t, "a@example.com")
		for range MaxCodeAttempts - 1 {
			if failed == MaxFailedCodesPerDay {
				break
			}
			f.svc.VerifyCode(context.Background(), id, wrongCode(code))
			failed++
		}
		f.now = f.now.Add(RequestTTL) // stay under the request limit
	}
	id, code, link := f.request(t, "a@example.com")
	if _, err := f.svc.VerifyCode(context.Background(), id, code); !errors.Is(err, ErrCodesLocked) {
		t.Fatalf("code after cap: got %v, want ErrCodesLocked", err)
	}
	if _, err := f.svc.VerifyLink(context.Background(), link); err != nil {
		t.Fatalf("link after cap: got %v, want success", err)
	}
}

func TestLinkEmail(t *testing.T) {
	f := newFixture(t)
	_, _, link := f.request(t, "ana@example.com")
	if got, err := f.svc.LinkEmail(context.Background(), link); err != nil || got != "ana@example.com" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := f.svc.LinkEmail(context.Background(), "bogus"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bogus token: got %v", err)
	}
}

func TestEmailDailyLimitPerAddress(t *testing.T) {
	f := newFixture(t)
	for i := 0; i < MaxEmailRequestsDay; i++ {
		if i > 0 && i%MaxEmailRequests == 0 {
			f.now = f.now.Add(RequestTTL) // past the 15-minute limit
		}
		f.request(t, "ana@example.com")
	}
	f.now = f.now.Add(RequestTTL)
	if _, err := f.svc.RequestSignIn(context.Background(), "ana@example.com"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("past the daily limit: %v", err)
	}
	f.now = f.now.Add(recordTTL)
	f.request(t, "ana@example.com") // a day later, it works again
}

func TestSignInEmailBudget(t *testing.T) {
	f := newFixture(t)
	for i := 0; i < MaxSignInEmailsPerDay; i++ {
		f.request(t, fmt.Sprintf("p%d@example.com", i))
	}
	if _, err := f.svc.RequestSignIn(context.Background(), "late@example.com"); !errors.Is(err, ErrEmailBudget) {
		t.Fatalf("past the site-wide budget: %v", err)
	}
	f.now = f.now.Add(recordTTL)
	f.request(t, "late@example.com")
}
