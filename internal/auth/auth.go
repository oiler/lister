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
	RequestTTL       = 15 * time.Minute
	SessionTTL       = 30 * 24 * time.Hour
	MaxCodeAttempts  = 5
	MaxEmailRequests = 5 // per RequestTTL window
)

var (
	// ErrInvalid covers every failed code, link, or session check. Callers
	// get one error so responses don't reveal which check failed.
	ErrInvalid     = errors.New("auth: invalid or expired")
	ErrBadEmail    = errors.New("auth: not a valid email address")
	ErrRateLimited = errors.New("auth: too many requests")
)

// Mailer sends one plain-text email.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

type User struct {
	ID    int64
	Email string
}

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
	return strings.ToLower(addr.Address), nil
}

// RequestSignIn creates a sign-in request for email and sends the link and
// code. It returns the request ID, which the browser keeps to submit the code.
func (s *Service) RequestSignIn(ctx context.Context, email string) (string, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return "", err
	}
	now := s.now()

	if _, err := s.DB.ExecContext(ctx,
		`DELETE FROM login_requests WHERE expires_at <= ?`, now.Add(-RequestTTL).Unix()); err != nil {
		return "", err
	}
	var recent int
	if err := s.DB.QueryRowContext(ctx,
		`SELECT count(*) FROM login_requests WHERE email = ? AND created_at > ?`,
		email, now.Add(-RequestTTL).Unix()).Scan(&recent); err != nil {
		return "", err
	}
	if recent >= MaxEmailRequests {
		return "", ErrRateLimited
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
	if _, err := s.DB.ExecContext(ctx,
		`INSERT INTO login_requests (id, email, link_hash, code_hash, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		id, email, hash(link), hash(code), now.Unix(), now.Add(RequestTTL).Unix()); err != nil {
		return "", err
	}

	body := fmt.Sprintf("Your lister sign-in code is %s\n\nOr open this link to sign in:\n%s/signin/link?t=%s\n\nThe code and link expire in 15 minutes. If you didn't ask to sign in, ignore this email.\n",
		code, s.BaseURL, link)
	if err := s.Mailer.Send(ctx, email, "Sign in to lister", body); err != nil {
		return "", err
	}
	return id, nil
}

// VerifyCode checks code against the request and, if it matches, uses up the
// request and returns a new session token.
func (s *Service) VerifyCode(ctx context.Context, requestID, code string) (string, error) {
	var codeHash []byte
	var email string
	err := s.DB.QueryRowContext(ctx,
		`SELECT code_hash, email FROM login_requests WHERE id = ?`, requestID).Scan(&codeHash, &email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrInvalid
	}
	if err != nil {
		return "", err
	}
	// consume checks expiry and prior use. Count the attempt before comparing,
	// so parallel guesses can't exceed the limit.
	res, err := s.DB.ExecContext(ctx,
		`UPDATE login_requests SET attempts = attempts + 1 WHERE id = ? AND attempts < ?`,
		requestID, MaxCodeAttempts)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return "", ErrInvalid
	}
	if subtle.ConstantTimeCompare(hash(strings.TrimSpace(code)), codeHash) != 1 {
		return "", ErrInvalid
	}
	return s.consume(ctx, `id = ?`, requestID, email)
}

// VerifyLink checks a link token and, if it's valid, uses up its request and
// returns a new session token.
func (s *Service) VerifyLink(ctx context.Context, token string) (string, error) {
	var email string
	err := s.DB.QueryRowContext(ctx,
		`SELECT email FROM login_requests WHERE link_hash = ?`, hash(token)).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrInvalid
	}
	if err != nil {
		return "", err
	}
	return s.consume(ctx, `link_hash = ?`, hash(token), email)
}

// consume marks the matching request used, only if it's still unused and
// unexpired, then signs the user in. The conditional update makes the request
// single-use even when two verifications race.
func (s *Service) consume(ctx context.Context, where string, arg any, email string) (string, error) {
	now := s.now().Unix()
	res, err := s.DB.ExecContext(ctx,
		`UPDATE login_requests SET used_at = ? WHERE `+where+` AND used_at IS NULL AND expires_at > ?`,
		now, arg, now)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return "", ErrInvalid
	}
	if _, err := s.DB.ExecContext(ctx,
		`INSERT INTO users (email, created_at) VALUES (?, ?) ON CONFLICT (email) DO NOTHING`,
		email, now); err != nil {
		return "", err
	}
	var userID int64
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM users WHERE email = ?`, email).Scan(&userID); err != nil {
		return "", err
	}
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	if _, err := s.DB.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		hash(token), userID, now, s.now().Add(SessionTTL).Unix()); err != nil {
		return "", err
	}
	return token, nil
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
