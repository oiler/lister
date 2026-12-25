package auth

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"lister/internal/store"
)

type captureMailer struct {
	mu   sync.Mutex
	last string
	to   []string // every recipient, in order
	fail string   // a recipient whose emails fail
}

func (m *captureMailer) Send(ctx context.Context, e Email) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if e.To == m.fail {
		return errors.New("send failed")
	}
	if !strings.HasPrefix(e.Subject, "lister: ") { // alerts leave the last sign-in email in place
		m.last = e.Body
	}
	m.to = append(m.to, e.To)
	return nil
}

// alerts counts the emails sent to addr.
func (m *captureMailer) alerts(addr string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, to := range m.to {
		if to == addr {
			n++
		}
	}
	return n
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
	id, err := f.svc.RequestSignIn(context.Background(), email, "")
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

func TestSessionRenewsWithUseAtMostDaily(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tok := f.signIn(t)
	f.now = f.now.Add(23 * time.Hour)
	if renewed, err := f.svc.RenewSession(ctx, tok); err != nil || renewed {
		t.Fatalf("renewed within a day: %v, %v", renewed, err)
	}
	f.now = f.now.Add(2 * time.Hour)
	if renewed, err := f.svc.RenewSession(ctx, tok); err != nil || !renewed {
		t.Fatalf("not renewed after a day: %v, %v", renewed, err)
	}
	// 30 days from the renewal, not from signing in.
	f.now = f.now.Add(SessionTTL - time.Minute)
	if _, err := f.svc.SessionUser(ctx, tok); err != nil {
		t.Fatalf("renewed session ended early: %v", err)
	}
	f.now = f.now.Add(2 * time.Minute)
	if _, err := f.svc.SessionUser(ctx, tok); !errors.Is(err, ErrInvalid) {
		t.Fatalf("got %v, want ErrInvalid", err)
	}
	// An expired session doesn't come back.
	if renewed, err := f.svc.RenewSession(ctx, tok); err != nil || renewed {
		t.Fatalf("renewed an expired session: %v, %v", renewed, err)
	}
}

func TestEmailRateLimit(t *testing.T) {
	f := newFixture(t)
	for range MaxEmailRequests {
		f.request(t, "a@example.com")
	}
	if _, err := f.svc.RequestSignIn(context.Background(), "a@example.com", ""); !errors.Is(err, ErrRateLimited) {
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
			if _, err := f.svc.RequestSignIn(context.Background(), "a@example.com", ""); err == nil {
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
	if _, err := f.svc.RequestSignIn(context.Background(), "ana@example.com", ""); !errors.Is(err, ErrRateLimited) {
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
	if _, err := f.svc.RequestSignIn(context.Background(), "late@example.com", ""); !errors.Is(err, ErrEmailBudget) {
		t.Fatalf("past the site-wide budget: %v", err)
	}
	f.now = f.now.Add(recordTTL)
	f.request(t, "late@example.com")
}

// The owner hears once a day when sign-in emails reach the alert level, and
// not again while the count stays there or dips and climbs back.
func TestSignInAlert(t *testing.T) {
	f := newFixture(t)
	f.svc.AlertEmail, f.svc.AlertAt = "owner@example.com", 3
	f.request(t, "p1@example.com")
	f.request(t, "p2@example.com")
	if n := f.mail.alerts("owner@example.com"); n != 0 {
		t.Fatalf("below the alert level: %d alerts", n)
	}
	f.request(t, "p3@example.com")
	if n := f.mail.alerts("owner@example.com"); n != 1 {
		t.Fatalf("at the alert level: %d alerts, want 1", n)
	}
	f.request(t, "p4@example.com")
	f.now = f.now.Add(recordTTL - time.Minute)
	f.request(t, "p5@example.com") // the count dipped to 1 as old requests aged out, so this is 2...
	f.request(t, "p6@example.com") // ...and this is 3 again, within the same day
	if n := f.mail.alerts("owner@example.com"); n != 1 {
		t.Fatalf("a second alert within a day: %d alerts, want 1", n)
	}
	f.now = f.now.Add(time.Hour)
	f.request(t, "p7@example.com")
	f.request(t, "p8@example.com") // the next day, p5 to p8 make 4
	if n := f.mail.alerts("owner@example.com"); n != 2 {
		t.Fatalf("the next day: %d alerts, want 2", n)
	}
}

// A failed alert leaves the next sign-in to try again, and a cancelled
// request doesn't stop it.
func TestSignInAlertRetries(t *testing.T) {
	f := newFixture(t)
	f.svc.AlertEmail, f.svc.AlertAt = "owner@example.com", 1
	f.mail.fail = "owner@example.com"
	f.request(t, "p1@example.com")
	f.mail.fail = ""
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // the person closed the tab
	f.svc.maybeAlert(ctx, 2, f.now)
	f.svc.maybeAlert(ctx, 3, f.now.Add(time.Minute)) // already sent today
	if n := f.mail.alerts("owner@example.com"); n != 1 {
		t.Fatalf("after a failed alert: %d alerts, want 1", n)
	}
}

// Without an address, the alert is only logged.
func TestSignInAlertUnset(t *testing.T) {
	f := newFixture(t)
	f.svc.AlertAt = 1
	f.request(t, "p1@example.com")
	if len(f.mail.to) != 1 {
		t.Fatalf("sent %v, want only the sign-in email", f.mail.to)
	}
}

// device signs in as email and returns the browser's new device token.
func (f *fixture) device(t *testing.T, email string) string {
	t.Helper()
	id, code, _ := f.request(t, email)
	if _, err := f.svc.VerifyCode(context.Background(), id, code); err != nil {
		t.Fatal(err)
	}
	d, err := f.svc.AddDevice(context.Background(), email, "")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestKnownDeviceHasItsOwnEmailAllowance(t *testing.T) {
	f := newFixture(t)
	dev := f.device(t, "ana@example.com")
	// An attacker uses up the address's daily sign-in emails from an unknown browser.
	for i := 1; i < MaxEmailRequestsDay; i++ {
		if i%MaxEmailRequests == 0 {
			f.now = f.now.Add(RequestTTL)
		}
		f.request(t, "ana@example.com")
	}
	f.now = f.now.Add(RequestTTL)
	if _, err := f.svc.RequestSignIn(context.Background(), "ana@example.com", ""); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("unknown browser: got %v, want ErrRateLimited", err)
	}
	if _, err := f.svc.RequestSignIn(context.Background(), "ana@example.com", dev); err != nil {
		t.Fatalf("known device: got %v, want success", err)
	}
	// A device token for another address doesn't count as known.
	other := f.device(t, "bo@example.com")
	if _, err := f.svc.RequestSignIn(context.Background(), "ana@example.com", other); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("other address's device: got %v, want ErrRateLimited", err)
	}
}

func TestKnownDeviceSkipsCodeLockout(t *testing.T) {
	f := newFixture(t)
	dev := f.device(t, "ana@example.com")
	for failed := 0; failed < MaxFailedCodesPerDay; {
		id, code, _ := f.request(t, "ana@example.com")
		for range MaxCodeAttempts - 1 {
			if failed == MaxFailedCodesPerDay {
				break
			}
			f.svc.VerifyCode(context.Background(), id, wrongCode(code))
			failed++
		}
		f.now = f.now.Add(RequestTTL)
	}
	id, err := f.svc.RequestSignIn(context.Background(), "ana@example.com", dev)
	if err != nil {
		t.Fatal(err)
	}
	code := codeRe.FindStringSubmatch(f.mail.last)[1]
	if _, err := f.svc.VerifyCode(context.Background(), id, code); err != nil {
		t.Fatalf("known device after lockout: got %v, want success", err)
	}
}

func TestDeviceExpires(t *testing.T) {
	f := newFixture(t)
	dev := f.device(t, "ana@example.com")
	f.now = f.now.Add(DeviceTTL)
	id, _ := f.svc.RequestSignIn(context.Background(), "ana@example.com", dev)
	if p, err := f.svc.Pending(context.Background(), id); err != nil || p.Known {
		t.Fatalf("expired device: got %+v, %v, want unknown", p, err)
	}
}

func TestDevicesCappedPerAddress(t *testing.T) {
	f := newFixture(t)
	first := f.device(t, "ana@example.com")
	for range MaxDevices {
		f.now = f.now.Add(time.Second)
		if _, err := f.svc.AddDevice(context.Background(), "ana@example.com", ""); err != nil {
			t.Fatal(err)
		}
	}
	id, _ := f.svc.RequestSignIn(context.Background(), "ana@example.com", first)
	if p, _ := f.svc.Pending(context.Background(), id); p.Known {
		t.Fatal("the oldest device is still known past the cap")
	}
}

func TestPending(t *testing.T) {
	f := newFixture(t)
	id, code, _ := f.request(t, "ana@example.com")
	p, err := f.svc.Pending(context.Background(), id)
	if err != nil || p != (Pending{Email: "ana@example.com", Open: true}) {
		t.Fatalf("open: got %+v, %v", p, err)
	}
	f.svc.VerifyCode(context.Background(), id, code)
	if p, err := f.svc.Pending(context.Background(), id); err != nil || p.Open || !p.Used || p.Email != "ana@example.com" {
		t.Fatalf("used: got %+v, %v", p, err)
	}
	id, _, _ = f.request(t, "ana@example.com")
	f.now = f.now.Add(RequestTTL)
	if p, err := f.svc.Pending(context.Background(), id); err != nil || p.Open || p.Used {
		t.Fatalf("expired: got %+v, %v", p, err)
	}
	if _, err := f.svc.Pending(context.Background(), "bogus"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bogus: got %v", err)
	}
}

func TestSignOutEverywhere(t *testing.T) {
	f := newFixture(t)
	one := f.signIn(t)
	two := f.signIn(t)
	dev, _ := f.svc.AddDevice(context.Background(), "a@example.com", "")
	other := f.device(t, "b@example.com")
	u, _ := f.svc.SessionUser(context.Background(), one)
	if err := f.svc.SignOutEverywhere(context.Background(), u.ID); err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{one, two} {
		if _, err := f.svc.SessionUser(context.Background(), tok); !errors.Is(err, ErrInvalid) {
			t.Fatalf("session after sign-out everywhere: got %v", err)
		}
	}
	id, _ := f.svc.RequestSignIn(context.Background(), "a@example.com", dev)
	if p, _ := f.svc.Pending(context.Background(), id); p.Known {
		t.Fatal("device still known after sign-out everywhere")
	}
	id, _ = f.svc.RequestSignIn(context.Background(), "b@example.com", other)
	if p, _ := f.svc.Pending(context.Background(), id); !p.Known {
		t.Fatal("another user's device was removed")
	}
}

func TestDeleteAccount(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tok := f.signIn(t)
	u, _ := f.svc.SessionUser(ctx, tok)
	f.svc.AddDevice(ctx, u.Email, "")
	bo := f.signInAs(t, "b@example.com")
	db := f.svc.DB
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO lists (id, owner_id, created_at, updated_at) VALUES ('mine', ?, 0, 0), ('bos', ?, 0, 0)`, u.ID, bo.ID)
	exec(`INSERT INTO items (id, list_id, position, created_at, updated_at, checked, checked_by) VALUES ('i1', 'mine', 1, 0, 0, 0, NULL), ('i2', 'bos', 1, 0, 0, 1, ?)`, u.ID)
	exec(`INSERT INTO shares (list_id, email, created_at) VALUES ('mine', 'b@example.com', 0), ('bos', ?, 0)`, u.Email)
	exec(`INSERT INTO invite_blocks (email, created_at) VALUES (?, 0)`, u.Email)
	exec(`INSERT INTO invites (owner_id, list_id, email, created_at) VALUES (?, 'mine', 'b@example.com', 0)`, u.ID)
	exec(`INSERT INTO optout_tokens (token_hash, email, created_at) VALUES (x'00', ?, 0)`, u.Email)

	if err := f.svc.DeleteAccount(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := db.QueryRow(q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM users WHERE email = 'a@example.com'`:                          0,
		`SELECT count(*) FROM sessions`:                                                     1, // b's
		`SELECT count(*) FROM devices WHERE email = 'a@example.com'`:                        0,
		`SELECT count(*) FROM login_requests WHERE email = 'a@example.com'`:                 1, // still count toward the day's limits
		`SELECT count(*) FROM invites WHERE owner_id IS NULL`:                               1, // still counts toward the invite caps
		`SELECT count(*) FROM optout_tokens`:                                                0,
		`SELECT count(*) FROM invite_blocks`:                                                1,
		`SELECT count(*) FROM lists`:                                                        1, // b's
		`SELECT count(*) FROM items WHERE list_id = 'mine'`:                                 0,
		`SELECT count(*) FROM shares`:                                                       0,
		`SELECT count(*) FROM items WHERE id = 'i2' AND checked = 1 AND checked_by IS NULL`: 1,
	} {
		if got := count(q); got != want {
			t.Errorf("%s: got %d, want %d", q, got, want)
		}
	}
	if _, err := f.svc.SessionUser(ctx, tok); !errors.Is(err, ErrInvalid) {
		t.Fatalf("session after delete: got %v", err)
	}
}

func (f *fixture) signInAs(t *testing.T, email string) User {
	t.Helper()
	id, code, _ := f.request(t, email)
	tok, err := f.svc.VerifyCode(context.Background(), id, code)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := f.svc.SessionUser(context.Background(), tok)
	return u
}

func TestKnownDeviceHasItsOwnShortAllowance(t *testing.T) {
	f := newFixture(t)
	dev := f.device(t, "ana@example.com")
	f.now = f.now.Add(RequestTTL)
	for range MaxEmailRequests {
		f.request(t, "ana@example.com")
	}
	if _, err := f.svc.RequestSignIn(context.Background(), "ana@example.com", dev); err != nil {
		t.Fatalf("known device: got %v, want success", err)
	}
}

func TestDeleteAccountTwice(t *testing.T) {
	f := newFixture(t)
	u := f.signInAs(t, "a@example.com")
	f.svc.DeleteAccount(context.Background(), u.ID)
	if err := f.svc.DeleteAccount(context.Background(), u.ID); err != nil {
		t.Fatalf("second delete: got %v, want nil", err)
	}
}

func TestAddDeviceReplacesTheBrowsersOldToken(t *testing.T) {
	f := newFixture(t)
	laptop := f.device(t, "ana@example.com")
	phone := f.device(t, "ana@example.com")
	for range MaxDevices + 1 {
		f.now = f.now.Add(time.Second)
		var err error
		if phone, err = f.svc.AddDevice(context.Background(), "ana@example.com", phone); err != nil {
			t.Fatal(err)
		}
	}
	id, _ := f.svc.RequestSignIn(context.Background(), "ana@example.com", laptop)
	if p, _ := f.svc.Pending(context.Background(), id); !p.Known {
		t.Fatal("repeated sign-ins on one browser pushed out another")
	}
	var n int
	f.svc.DB.QueryRow(`SELECT count(*) FROM devices`).Scan(&n)
	if n != 2 {
		t.Fatalf("%d device rows, want 2", n)
	}
}

func TestSignOutEverywhereClosesOpenRequests(t *testing.T) {
	f := newFixture(t)
	u := f.signInAs(t, "a@example.com")
	id, code, _ := f.request(t, "a@example.com")
	f.svc.SignOutEverywhere(context.Background(), u.ID)
	if _, err := f.svc.VerifyCode(context.Background(), id, code); !errors.Is(err, ErrInvalid) {
		t.Fatalf("code after sign-out everywhere: got %v", err)
	}
	_, _, link := f.request(t, "a@example.com")
	if _, err := f.svc.VerifyLink(context.Background(), link); err != nil {
		t.Fatalf("a new request after sign-out everywhere: got %v", err)
	}
}

func TestSignOutEverywhereStopsAgentCodes(t *testing.T) {
	f := newFixture(t)
	u := f.signInAs(t, "ana@example.com")
	if _, err := f.svc.DB.Exec(`INSERT INTO oauth_clients (id, name, redirect_uris, created_at) VALUES ('lc_x', 'App', '[]', 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.DB.Exec(`INSERT INTO oauth_codes (code_hash, client_id, user_id, redirect_uri, challenge, created_at, expires_at) VALUES (x'00', 'lc_x', ?, '', '', 0, 9999999999)`, u.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.SignOutEverywhere(context.Background(), u.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	f.svc.DB.QueryRow(`SELECT count(*) FROM oauth_codes WHERE used_at IS NULL`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d unused agent codes survived", n)
	}
}
