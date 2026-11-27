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
	"math/big"
	"net/mail"
	"strings"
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
	recordTTL             = 24 * time.Hour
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
func (s *Service) RequestSignIn(ctx context.Context, email string) (string, error) {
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
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM login_requests WHERE created_at <= ?`, now.Add(-recordTTL).Unix()); err != nil {
			return err
		}
		// Rows older than a day are gone, so these counts cover the last day.
		var recent, today, siteWide int
		if err := tx.QueryRowContext(ctx,
			`SELECT coalesce(sum(email = ? AND created_at > ?), 0), coalesce(sum(email = ?), 0), count(*) FROM login_requests`,
			email, now.Add(-RequestTTL).Unix(), email).Scan(&recent, &today, &siteWide); err != nil {
			return err
		}
		if recent >= MaxEmailRequests || today >= MaxEmailRequestsDay {
			return ErrRateLimited
		}
		if siteWide >= MaxSignInEmailsPerDay {
			return ErrEmailBudget
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO login_requests (id, email, link_hash, code_hash, created_at, expires_at)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			id, email, hash(link), hash(code), now.Unix(), now.Add(RequestTTL).Unix())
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
	return id, nil
}

// RequestEmail returns the address of an open sign-in request.
func (s *Service) RequestEmail(ctx context.Context, requestID string) (string, error) {
	return s.openRequestEmail(ctx, `id = ?`, requestID)
}

// LinkEmail returns the address a link token signs in, without using it up.
func (s *Service) LinkEmail(ctx context.Context, token string) (string, error) {
	return s.openRequestEmail(ctx, `link_hash = ?`, hash(token))
}

func (s *Service) openRequestEmail(ctx context.Context, where string, arg any) (string, error) {
	var email string
	err := s.DB.QueryRowContext(ctx,
		`SELECT email FROM login_requests WHERE `+where+` AND used_at IS NULL AND expires_at > ?`,
		arg, s.now().Unix()).Scan(&email)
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
		err := tx.QueryRowContext(ctx,
			`SELECT code_hash, email FROM login_requests WHERE id = ?`, requestID).Scan(&codeHash, &email)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalid
		}
		if err != nil {
			return err
		}
		// Count failed attempts across the address's requests for the last
		// day, so starting new requests doesn't give an attacker fresh guesses.
		var failed int
		if err := tx.QueryRowContext(ctx,
			`SELECT coalesce(sum(attempts), 0) FROM login_requests WHERE email = ? AND created_at > ?`,
			email, s.now().Add(-recordTTL).Unix()).Scan(&failed); err != nil {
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

// SignOut deletes the session.
func (s *Service) SignOut(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hash(token))
	return err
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
