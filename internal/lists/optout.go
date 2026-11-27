package lists

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"time"

	"lister/internal/auth"
)

// optoutTTL is how long the stop-invites link in an invite email works.
const optoutTTL = 365 * 24 * time.Hour

// OptOutToken makes a token for the stop-invites link in an invite email to
// email. Only its hash is stored.
func (s *Service) OptOutToken(ctx context.Context, email string) (string, error) {
	email, err := auth.NormalizeEmail(email)
	if err != nil {
		return "", ErrInvalid
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	now := s.now()
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM optout_tokens WHERE created_at <= ?`, now-int64(optoutTTL.Seconds())); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO optout_tokens (token_hash, email, created_at) VALUES (?, ?, ?)`, tokenHash(token), email, now)
		return err
	})
	return token, err
}

// OptOutEmail returns the address a stop-invites token belongs to, or
// ErrNotFound.
func (s *Service) OptOutEmail(ctx context.Context, token string) (string, error) {
	var email string
	err := s.DB.QueryRowContext(ctx,
		`SELECT email FROM optout_tokens WHERE token_hash = ? AND created_at > ?`,
		tokenHash(token), s.now()-int64(optoutTTL.Seconds())).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return email, err
}

// BlockInvites stops invite emails to the token's address. Shares still work;
// the address just gets no more emails about them. Blocking twice is fine.
func (s *Service) BlockInvites(ctx context.Context, token string) (string, error) {
	email, err := s.OptOutEmail(ctx, token)
	if err != nil {
		return "", err
	}
	return email, s.BlockInvitesTo(ctx, email)
}

// BlockInvitesTo stops invite emails to the address, for a signed-in
// person turning their own invites off. Blocking twice is fine.
func (s *Service) BlockInvitesTo(ctx context.Context, email string) error {
	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO invite_blocks (email, created_at) VALUES (?, ?) ON CONFLICT (email) DO NOTHING`, email, s.now())
	return err
}

// UnblockInvites turns invite emails back on for the address.
func (s *Service) UnblockInvites(ctx context.Context, email string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM invite_blocks WHERE email = ?`, email)
	return err
}

// InvitesBlocked reports whether the address turned invites off.
func (s *Service) InvitesBlocked(ctx context.Context, email string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM invite_blocks WHERE email = ?`, email).Scan(&n)
	return n > 0, err
}

func tokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
