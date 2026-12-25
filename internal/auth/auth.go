// Package auth handles sign-in by email link or code, and sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/mail"
	"strings"
	"sync"
	"time"
)

const (
	RequestTTL           = 15 * time.Minute
	SessionTTL           = 30 * 24 * time.Hour
	MaxCodeAttempts      = 5  // per sign-in request
	MaxEmailRequests     = 5  // per address per RequestTTL
	MaxFailedCodesPerDay = 10 // per address, across requests; links still work after
	MaxEmailRequestsDay  = 10 // per address per day
	// MaxSignInEmailsPerDay keeps sign-in emails, site-wide, inside the mail
	// provider's daily quota (Resend's free tier allows 100), with room left
	// for invites. See lists.MaxInvitesSiteWide.
	MaxSignInEmailsPerDay = 70
	// SignInAlertAt is how many sign-in emails in a day make lister tell the
	// owner, once a day, that the budget is running out. With the alert,
	// the worst day sends 70 + 25 invites + 1 = 96 emails, under 100.
	SignInAlertAt = 50
	recordTTL             = 24 * time.Hour
	// PendingTTL is how long the browser keeps a sign-in request's ID, so the
	// code page can say a code expired instead of showing a blank form.
	PendingTTL = recordTTL
	// DeviceTTL is how long a browser that signed in stays a known device.
	DeviceTTL  = 365 * 24 * time.Hour
	MaxDevices = 10 // per address; the oldest goes first
)

var (
	// ErrInvalid covers every failed code, link, or session check. Callers
	// get one error so responses don't reveal which check failed.
	ErrInvalid     = errors.New("auth: invalid or expired")
	ErrBadEmail    = errors.New("auth: not a valid email address")
	ErrRateLimited = errors.New("auth: too many requests")
	// ErrEmailBudget means lister sent all the sign-in emails it can today.
	ErrEmailBudget = errors.New("auth: daily email budget spent")
	// ErrCodesLocked means the address hit MaxFailedCodesPerDay. Links still work.
	ErrCodesLocked = errors.New("auth: codes paused for this address")

	// errWrongCode tells inTx to commit, because the attempt count must persist.
	errWrongCode = errors.New("auth: wrong code")
)

// Email is one plain-text message. Headers holds extra headers, such as
// List-Unsubscribe; senders set From, To, and Subject themselves.
type Email struct {
	To      string
	Subject string
	Body    string
	Headers map[string]string
}

// Mailer sends one plain-text email.
type Mailer interface {
	Send(ctx context.Context, m Email) error
}

type User struct {
	ID    int64
	Email string
}

// Service runs sign-in against DB. Methods that check and then write do both
// in one transaction. The store allows one connection, so a transaction also
// serializes those methods against each other.
type Service struct {
	DB      *sql.DB
	Mailer  Mailer
	BaseURL string           // origin for sign-in links, without a trailing slash
	Now     func() time.Time // replaced in tests
	// AlertEmail gets one email a day when sign-in emails reach AlertAt.
	// Empty sends none, and the warning is only logged.
	AlertEmail string
	AlertAt    int // 0 means SignInAlertAt; tests lower it
	Log        *slog.Logger

	alertMu   sync.Mutex
	alertedAt time.Time // the last alert, kept in memory, so a restart may send one more
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// NormalizeEmail returns the lowercased address, or ErrBadEmail if the input
// isn't a bare address.
func NormalizeEmail(input string) (string, error) {
	input = strings.TrimSpace(input)
	if len(input) == 0 || len(input) > 254 {
		return "", ErrBadEmail
	}
	addr, err := mail.ParseAddress(input)
	if err != nil || addr.Address != input {
		return "", ErrBadEmail
	}
	// Printable ASCII only. Addresses are shown to other people, and Unicode
	// would allow invisible or direction-changing characters in them.
	for i := 0; i < len(input); i++ {
		if input[i] < 0x21 || input[i] > 0x7e {
			return "", ErrBadEmail
		}
	}
	return strings.ToLower(addr.Address), nil
}

// RequestSignIn creates a sign-in request for email and sends the link and
// code. It returns the request ID, which the browser keeps to submit the code.
// device is the browser's device token, or empty. A request from a known
// device for the same address counts against its own per-address limits, so
// someone else can't use them up.
func (s *Service) RequestSignIn(ctx context.Context, email, device string) (string, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return "", err
	}
	id, err := randomToken()
	if err != nil {
		return "", err
	}
	link, err := randomToken()
	if err != nil {
		return "", err
	}
	code, err := randomCode()
	if err != nil {
		return "", err
	}

	now := s.now()
	var sent int // sign-in emails in the last day, this one included
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM login_requests WHERE created_at <= ?`, now.Add(-recordTTL).Unix()); err != nil {
			return err
		}
		known, err := s.knownDevice(ctx, tx, device, email)
		if err != nil {
			return err
		}
		// Rows older than a day are gone, so these counts cover the last day.
		var recent, today, siteWide int
		if err := tx.QueryRowContext(ctx,
			`SELECT coalesce(sum(email = ? AND known = ? AND created_at > ?), 0),
			        coalesce(sum(email = ? AND known = ?), 0), count(*) FROM login_requests`,
			email, known, now.Add(-RequestTTL).Unix(), email, known).Scan(&recent, &today, &siteWide); err != nil {
			return err
		}
		if recent >= MaxEmailRequests || today >= MaxEmailRequestsDay {
			return ErrRateLimited
		}
		if siteWide >= MaxSignInEmailsPerDay {
			return ErrEmailBudget
		}
		sent = siteWide + 1
		_, err = tx.ExecContext(ctx,
			`INSERT INTO login_requests (id, email, link_hash, code_hash, created_at, expires_at, known)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, email, hash(link), hash(code), now.Unix(), now.Add(RequestTTL).Unix(), known)
		return err
	})
	if err != nil {
		return "", err
	}

	body := fmt.Sprintf("Your lister sign-in code is %s\n\nOr open this link to sign in:\n%s/signin/link?t=%s\n\nThe code and link expire in 15 minutes. If you didn't ask to sign in, ignore this email.\n",
		code, s.BaseURL, link)
	if err := s.Mailer.Send(ctx, Email{To: email, Subject: "Sign in to lister", Body: body}); err != nil {
		return "", err
	}
	s.maybeAlert(ctx, sent, now)
	return id, nil
}

// maybeAlert tells the owner, at most once a day, that sign-in emails have
// reached the alert level. The count is over the last 24 hours, so it can
// dip and climb back; the once-a-day rule keeps that to one email. The alert
// doesn't follow the request's cancellation, so a closed tab can't stop it.
// A failed alert is logged, doesn't fail the sign-in, and leaves the next
// sign-in to try again.
func (s *Service) maybeAlert(ctx context.Context, sent int, now time.Time) {
	at := s.AlertAt
	if at <= 0 {
		at = SignInAlertAt
	}
	if sent < at {
		return
	}
	s.alertMu.Lock()
	prev := s.alertedAt
	due := prev.IsZero() || now.Sub(prev) >= recordTTL
	if due {
		s.alertedAt = now
	}
	s.alertMu.Unlock()
	if !due {
		return
	}
	if s.Log != nil {
		s.Log.Warn("sign-in emails near the daily cap", "event", "signin_budget_warning", "sent", sent, "max", MaxSignInEmailsPerDay)
	}
	if s.AlertEmail == "" {
		return
	}
	body := fmt.Sprintf("Lister has sent %d of its %d sign-in emails in the last 24 hours. At %d, sign-in stops until older requests age out.\n\nRaise the cap or move to a paid email plan if this keeps happening.\n",
		sent, MaxSignInEmailsPerDay, MaxSignInEmailsPerDay)
	sendCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
	defer cancel()
	if err := s.Mailer.Send(sendCtx, Email{To: s.AlertEmail, Subject: "lister: sign-in emails are running out", Body: body}); err != nil {
		s.alertMu.Lock()
		if s.alertedAt.Equal(now) {
			s.alertedAt = prev
		}
		s.alertMu.Unlock()
		if s.Log != nil {
			s.Log.Error("sign-in alert email", "err", err)
		}
	}
}

func (s *Service) knownDevice(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, device, email string) (bool, error) {
	if device == "" {
		return false, nil
	}
	var n int
	err := q.QueryRowContext(ctx,
		`SELECT count(*) FROM devices WHERE token_hash = ? AND email = ? AND expires_at > ?`,
		hash(device), email, s.now().Unix()).Scan(&n)
	return n > 0, err
}

// Pending describes a sign-in request from the last day.
type Pending struct {
	Email string
	Known bool // started from a known device for Email
	Used  bool // a code or link already signed in with it
	Open  bool // not used and not expired
}

// Pending returns the sign-in request with this ID, or ErrInvalid if there's
// none from the last day.
func (s *Service) Pending(ctx context.Context, requestID string) (Pending, error) {
	var p Pending
	now := s.now().Unix()
	err := s.DB.QueryRowContext(ctx,
		`SELECT email, known, used_at IS NOT NULL, used_at IS NULL AND expires_at > ? FROM login_requests WHERE id = ? AND created_at > ?`,
		now, requestID, now-int64(recordTTL.Seconds())).Scan(&p.Email, &p.Known, &p.Used, &p.Open)
	if errors.Is(err, sql.ErrNoRows) {
		return Pending{}, ErrInvalid
	}
	return p, err
}

// LinkEmail returns the address a link token signs in, without using it up.
func (s *Service) LinkEmail(ctx context.Context, token string) (string, error) {
	var email string
	err := s.DB.QueryRowContext(ctx,
		`SELECT email FROM login_requests WHERE link_hash = ? AND used_at IS NULL AND expires_at > ?`,
		hash(token), s.now().Unix()).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrInvalid
	}
	return email, err
}

// VerifyCode checks code against the request and, if it matches, uses up the
// request and returns a new session token.
func (s *Service) VerifyCode(ctx context.Context, requestID, code string) (string, error) {
	var token string
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var codeHash []byte
		var email string
		var known bool
		err := tx.QueryRowContext(ctx,
			`SELECT code_hash, email, known FROM login_requests WHERE id = ?`, requestID).Scan(&codeHash, &email, &known)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalid
		}
		if err != nil {
			return err
		}
		// Count failed attempts across the address's requests for the last
		// day, so starting new requests doesn't give an attacker fresh guesses.
		// Known devices count apart, so an attacker can't pause their codes.
		var failed int
		if err := tx.QueryRowContext(ctx,
			`SELECT coalesce(sum(attempts), 0) FROM login_requests WHERE email = ? AND known = ? AND created_at > ?`,
			email, known, s.now().Add(-recordTTL).Unix()).Scan(&failed); err != nil {
			return err
		}
		if failed >= MaxFailedCodesPerDay {
			return ErrCodesLocked
		}
		if subtle.ConstantTimeCompare(hash(strings.TrimSpace(code)), codeHash) != 1 {
			if _, err := tx.ExecContext(ctx,
				`UPDATE login_requests SET attempts = attempts + 1 WHERE id = ?`, requestID); err != nil {
				return err
			}
			return errWrongCode
		}
		var attempts int
		if err := tx.QueryRowContext(ctx,
			`SELECT attempts FROM login_requests WHERE id = ?`, requestID).Scan(&attempts); err != nil {
			return err
		}
		if attempts >= MaxCodeAttempts {
			return ErrInvalid
		}
		token, err = s.consume(ctx, tx, `id = ?`, requestID, email)
		return err
	})
	if errors.Is(err, errWrongCode) {
		return "", ErrInvalid
	}
	return token, err
}

// VerifyLink checks a link token and, if it's valid, uses up its request and
// returns a new session token.
func (s *Service) VerifyLink(ctx context.Context, token string) (string, error) {
	var session string
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var email string
		err := tx.QueryRowContext(ctx,
			`SELECT email FROM login_requests WHERE link_hash = ?`, hash(token)).Scan(&email)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalid
		}
		if err != nil {
			return err
		}
		session, err = s.consume(ctx, tx, `link_hash = ?`, hash(token), email)
		return err
	})
	return session, err
}

// consume marks the matching request used, only if it's still unused and
// unexpired, then signs the user in.
func (s *Service) consume(ctx context.Context, tx *sql.Tx, where string, arg any, email string) (string, error) {
	now := s.now().Unix()
	res, err := tx.ExecContext(ctx,
		`UPDATE login_requests SET used_at = ? WHERE `+where+` AND used_at IS NULL AND expires_at > ?`,
		now, arg, now)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return "", ErrInvalid
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO users (email, created_at) VALUES (?, ?) ON CONFLICT (email) DO NOTHING`,
		email, now); err != nil {
		return "", err
	}
	var userID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE email = ?`, email).Scan(&userID); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now); err != nil {
		return "", err
	}
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		hash(token), userID, now, s.now().Add(SessionTTL).Unix()); err != nil {
		return "", err
	}
	return token, nil
}

// inTx runs fn in a transaction. It commits when fn succeeds or returns
// errWrongCode, and rolls back otherwise.
func (s *Service) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	ferr := fn(tx)
	if ferr != nil && !errors.Is(ferr, errWrongCode) {
		tx.Rollback()
		return ferr
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return ferr
}

// SessionUser returns the user for a session token.
func (s *Service) SessionUser(ctx context.Context, token string) (User, error) {
	var u User
	err := s.DB.QueryRowContext(ctx,
		`SELECT u.id, u.email FROM sessions s JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = ? AND s.expires_at > ?`,
		hash(token), s.now().Unix()).Scan(&u.ID, &u.Email)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrInvalid
	}
	return u, err
}

// RenewSession moves a live session's expiry to SessionTTL from now, so a
// session lasts SessionTTL from its last use. It writes only when the
// expiry is more than a day behind, and reports whether it did, so the
// caller can send a fresh cookie.
func (s *Service) RenewSession(ctx context.Context, token string) (bool, error) {
	now := s.now()
	until := now.Add(SessionTTL).Unix()
	var expires int64
	err := s.DB.QueryRowContext(ctx,
		`SELECT expires_at FROM sessions WHERE token_hash = ? AND expires_at > ?`, hash(token), now.Unix()).Scan(&expires)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && expires > until-int64((24*time.Hour).Seconds())) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = s.DB.ExecContext(ctx,
		`UPDATE sessions SET expires_at = ? WHERE token_hash = ? AND expires_at > ?`, until, hash(token), now.Unix())
	return err == nil, err
}

// SignOut deletes the session.
func (s *Service) SignOut(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hash(token))
	return err
}

// AddDevice records the browser that just signed in as email as a known
// device, and returns the token for its cookie. current is the browser's
// old device token, or empty; it's replaced, so signing in again on one
// browser doesn't push out others. An address keeps its MaxDevices newest
// devices.
func (s *Service) AddDevice(ctx context.Context, email, current string) (string, error) {
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	now := s.now()
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM devices WHERE expires_at <= ? OR token_hash = ?`, now.Unix(), hash(current)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO devices (token_hash, email, created_at, expires_at) VALUES (?, ?, ?, ?)`,
			hash(token), email, now.Unix(), now.Add(DeviceTTL).Unix()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			`DELETE FROM devices WHERE email = ? AND token_hash NOT IN
			 (SELECT token_hash FROM devices WHERE email = ? ORDER BY created_at DESC, rowid DESC LIMIT ?)`,
			email, email, MaxDevices)
		return err
	})
	return token, err
}

// SignOutEverywhere ends all the user's sessions, forgets their devices,
// closes their open sign-in requests, so a code someone else holds stops
// working, and disconnects their agents.
func (s *Service) SignOutEverywhere(ctx context.Context, userID int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM devices WHERE email = (SELECT email FROM users WHERE id = ?)`, userID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE login_requests SET used_at = ? WHERE used_at IS NULL AND email = (SELECT email FROM users WHERE id = ?)`,
			s.now().Unix(), userID); err != nil {
			return err
		}
		// Unused codes go too, so a code issued a moment ago can't become a
		// new connection.
		if _, err := tx.ExecContext(ctx, `DELETE FROM oauth_codes WHERE user_id = ? AND used_at IS NULL`, userID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM oauth_grants WHERE user_id = ?`, userID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
		return err
	})
}

// DeleteAccount removes the user and what's tied to their address: their
// sessions, devices, opt-out tokens, their lists, and shares to them. Their
// checks on others' lists stay, with no checker. Rows that daily limits count
// stay until they age out in a day, so deleting and signing up again doesn't
// reset them: sign-in requests, and invites they sent, which lose their
// owner. An invite block stays, because it's the person's choice about their
// address, not their account. Deleting an account that's already gone is a
// no-op, for a double-submitted form.
func (s *Service) DeleteAccount(ctx context.Context, userID int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var email string
		err := tx.QueryRowContext(ctx, `SELECT email FROM users WHERE id = ?`, userID).Scan(&email)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		for _, q := range []string{
			`DELETE FROM shares WHERE email = ?`,
			`DELETE FROM devices WHERE email = ?`,
			`DELETE FROM optout_tokens WHERE email = ?`,
		} {
			if _, err := tx.ExecContext(ctx, q, email); err != nil {
				return err
			}
		}
		// Cascades to sessions, and lists with their items and shares.
		_, err = tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, userID)
		return err
	})
}

func hash(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func randomCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}
