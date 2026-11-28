// Package oauth is lister's OAuth 2.1 authorization server, for agents that
// connect to the MCP server. Clients register themselves (RFC 7591) and are
// all public: PKCE with S256 protects every code instead of a client secret.
package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"lister/internal/auth"
)

const (
	CodeTTL    = 2 * time.Minute
	AccessTTL  = time.Hour
	RefreshTTL = 30 * 24 * time.Hour // from the token's last use
	// RefreshGrace is how long after a rotation the replaced refresh token
	// is refused without ending the connection, for a client retrying a
	// refresh whose response it lost.
	RefreshGrace = 30 * time.Second
	// ClientTTL is how long a registered client with no grant is kept.
	ClientTTL       = 24 * time.Hour
	MaxClientName   = 100
	MaxRedirectURIs = 5
	maxRedirectLen  = 500
	// usedEvery limits writes to last_used_at, which every MCP call would
	// otherwise make.
	usedEvery = time.Minute
	// Scope is the one scope: everything the person can do that the tools allow.
	Scope = "lists"
)

var (
	ErrInvalidClient = errors.New("oauth: invalid client metadata")
	ErrNotFound      = errors.New("oauth: not found")
	// ErrInvalidGrant covers every refused code or refresh token, so the
	// token endpoint answers the same way whichever check failed.
	ErrInvalidGrant = errors.New("oauth: invalid grant")
	ErrInvalidToken = errors.New("oauth: invalid access token")
	// ErrCodeReused and ErrRefreshReused wrap ErrInvalidGrant. Each means a
	// code or token was copied, so the grant it belonged to was revoked.
	ErrCodeReused    = &reuse{"oauth: code used twice; grant revoked"}
	ErrRefreshReused = &reuse{"oauth: replaced refresh token used; grant revoked"}
)

type reuse struct{ msg string }

func (e *reuse) Error() string { return e.msg }
func (e *reuse) Unwrap() error { return ErrInvalidGrant }

type Service struct {
	DB  *sql.DB
	Now func() time.Time // replaced in tests
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Client is a registered app, such as Claude.
type Client struct {
	ID           string
	Name         string // the client's own claim, shown as such
	RedirectURIs []string
	CreatedAt    int64
}

// Tokens is a token response.
type Tokens struct {
	Access    string
	Refresh   string
	ExpiresIn int // seconds
}

// Grant is one person's connection of one client.
type Grant struct {
	ID         string
	ClientName string
	CreatedAt  int64
	LastUsedAt int64
}

// Register adds a client. It first deletes clients older than ClientTTL that
// never got a grant, so registrations nobody finished don't pile up.
func (s *Service) Register(ctx context.Context, name string, redirectURIs []string) (Client, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "An unnamed app"
	}
	if !validName(name) || len(redirectURIs) == 0 || len(redirectURIs) > MaxRedirectURIs {
		return Client{}, ErrInvalidClient
	}
	for _, u := range redirectURIs {
		if !validRedirect(u) {
			return Client{}, ErrInvalidClient
		}
	}
	uris, err := json.Marshal(redirectURIs)
	if err != nil {
		return Client{}, err
	}
	c := Client{ID: "lc_" + token(), Name: name, RedirectURIs: redirectURIs, CreatedAt: s.now().Unix()}
	if _, err := s.DB.ExecContext(ctx,
		`DELETE FROM oauth_clients WHERE created_at <= ? AND granted_at IS NULL`,
		s.now().Add(-ClientTTL).Unix()); err != nil {
		return Client{}, err
	}
	_, err = s.DB.ExecContext(ctx,
		`INSERT INTO oauth_clients (id, name, redirect_uris, created_at) VALUES (?, ?, ?, ?)`,
		c.ID, c.Name, string(uris), c.CreatedAt)
	return c, err
}

// validName allows printable text only. Format characters are refused too,
// so a name can't reverse the text around it on the consent page.
func validName(name string) bool {
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > MaxClientName {
		return false
	}
	for _, r := range name {
		if !unicode.IsPrint(r) && r != ' ' || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}

// hostname allows letters, digits, dots, and dashes, and an optional port.
// The consent page puts the host in its CSP header, which other characters
// could change, and CSP can't name an IPv6 address.
var hostname = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]{1,5})?$`)

// validRedirect allows https URLs, and http on localhost or 127.0.0.1 for
// apps on the person's own computer, such as Claude Code.
func validRedirect(raw string) bool {
	if len(raw) > maxRedirectLen {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || !hostname.MatchString(u.Host) || u.User != nil || u.Fragment != "" || strings.Contains(raw, "#") {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		return isLoopback(u.Hostname())
	}
	return false
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// AllowsRedirect reports whether uri is one of the client's redirect URIs.
// The match is exact, except that a loopback URI's port may differ, because
// apps on the person's computer listen on whatever port is free (RFC 8252).
func (c Client) AllowsRedirect(uri string) bool {
	u, err := url.Parse(uri)
	if err != nil {
		return false
	}
	for _, r := range c.RedirectURIs {
		if r == uri {
			return true
		}
		ru, err := url.Parse(r)
		if err == nil && ru.Scheme == "http" && u.Scheme == "http" && isLoopback(ru.Hostname()) &&
			ru.Hostname() == u.Hostname() && ru.Path == u.Path && ru.RawQuery == u.RawQuery && u.User == nil && u.Fragment == "" {
			return true
		}
	}
	return false
}

// Client returns a registered client.
func (s *Service) Client(ctx context.Context, id string) (Client, error) {
	c := Client{ID: id}
	var uris string
	err := s.DB.QueryRowContext(ctx,
		`SELECT name, redirect_uris, created_at FROM oauth_clients WHERE id = ?`, id).Scan(&c.Name, &uris, &c.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Client{}, ErrNotFound
	}
	if err != nil {
		return Client{}, err
	}
	return c, json.Unmarshal([]byte(uris), &c.RedirectURIs)
}

// ValidChallenge reports whether a PKCE S256 challenge has the right form:
// base64url without padding, of a SHA-256 hash.
func ValidChallenge(c string) bool {
	b, err := base64.RawURLEncoding.DecodeString(c)
	return err == nil && len(b) == sha256.Size
}

// validVerifier checks a PKCE verifier's form (RFC 7636 section 4.1).
func validVerifier(v string) bool {
	if len(v) < 43 || len(v) > 128 {
		return false
	}
	for _, r := range v {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-._~", r)) {
			return false
		}
	}
	return true
}

// IssueCode makes an authorization code for the person, after they allowed
// the client on the consent page. The caller has checked the client, the
// redirect URI, and the challenge.
func (s *Service) IssueCode(ctx context.Context, clientID string, userID int64, redirectURI, challenge string) (string, error) {
	code := token()
	now := s.now()
	// Used and expired codes are kept a while, so a code that comes back
	// late is still caught as reused.
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM oauth_codes WHERE created_at <= ?`, now.Add(-time.Hour).Unix()); err != nil {
		return "", err
	}
	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO oauth_codes (code_hash, client_id, user_id, redirect_uri, challenge, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		hash(code), clientID, userID, redirectURI, challenge, now.Unix(), now.Add(CodeTTL).Unix())
	return code, err
}

// ExchangeCode trades a code for tokens, and creates the grant. Any refused
// try uses the code up. A code that was already exchanged revokes the grant
// it made, because someone else holds a copy.
func (s *Service) ExchangeCode(ctx context.Context, clientID, code, redirectURI, verifier string) (Tokens, error) {
	var tok Tokens
	var reused bool
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var cClient, cRedirect, cChallenge string
		var userID, expires int64
		var usedAt sql.NullInt64
		var grantID sql.NullString
		err := tx.QueryRowContext(ctx,
			`SELECT client_id, user_id, redirect_uri, challenge, expires_at, used_at, grant_id FROM oauth_codes WHERE code_hash = ?`,
			hash(code)).Scan(&cClient, &userID, &cRedirect, &cChallenge, &expires, &usedAt, &grantID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalidGrant
		}
		if err != nil {
			return err
		}
		now := s.now()
		if usedAt.Valid {
			if grantID.Valid {
				if _, err := tx.ExecContext(ctx, `DELETE FROM oauth_grants WHERE id = ?`, grantID.String); err != nil {
					return err
				}
				reused = true
				return nil
			}
			return ErrInvalidGrant
		}
		if _, err := tx.ExecContext(ctx, `UPDATE oauth_codes SET used_at = ? WHERE code_hash = ?`, now.Unix(), hash(code)); err != nil {
			return err
		}
		sum := sha256.Sum256([]byte(verifier))
		if cClient != clientID || cRedirect != redirectURI || expires <= now.Unix() || !validVerifier(verifier) ||
			subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(cChallenge)) != 1 {
			return errRefused
		}
		// Connecting the same app again replaces the earlier connection.
		if _, err := tx.ExecContext(ctx, `DELETE FROM oauth_grants WHERE client_id = ? AND user_id = ?`, clientID, userID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE oauth_clients SET granted_at = ? WHERE id = ? AND granted_at IS NULL`, now.Unix(), clientID); err != nil {
			return err
		}
		id := "lg_" + token()
		tok = newTokens()
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO oauth_grants (id, client_id, user_id, access_hash, access_expires, refresh_hash, refresh_expires, created_at, last_used_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, clientID, userID, hash(tok.Access), now.Add(AccessTTL).Unix(), hash(tok.Refresh), now.Add(RefreshTTL).Unix(), now.Unix(), now.Unix()); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE oauth_codes SET grant_id = ? WHERE code_hash = ?`, id, hash(code))
		return err
	})
	if err == nil && reused {
		return Tokens{}, ErrCodeReused
	}
	if errors.Is(err, errRefused) {
		return Tokens{}, ErrInvalidGrant
	}
	return tok, err
}

// Refresh trades a refresh token for new tokens, replacing both. The
// replaced refresh token coming back means it leaked, so that revokes the
// grant.
func (s *Service) Refresh(ctx context.Context, clientID, refresh string) (Tokens, error) {
	// Each step is one statement, so none needs a transaction.
	now := s.now()
	res, err := s.DB.ExecContext(ctx, `DELETE FROM oauth_grants WHERE old_refresh_hash = ? AND client_id = ? AND refreshed_at <= ?`,
		hash(refresh), clientID, now.Add(-RefreshGrace).Unix())
	if err != nil {
		return Tokens{}, err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return Tokens{}, ErrRefreshReused
	}
	tok := newTokens()
	res, err = s.DB.ExecContext(ctx,
		`UPDATE oauth_grants SET access_hash = ?, access_expires = ?, old_refresh_hash = refresh_hash,
		 refresh_hash = ?, refresh_expires = ?, refreshed_at = ?, last_used_at = ?
		 WHERE refresh_hash = ? AND client_id = ? AND refresh_expires > ?`,
		hash(tok.Access), now.Add(AccessTTL).Unix(), hash(tok.Refresh), now.Add(RefreshTTL).Unix(), now.Unix(), now.Unix(),
		hash(refresh), clientID, now.Unix())
	if err != nil {
		return Tokens{}, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return Tokens{}, ErrInvalidGrant
	}
	return tok, nil
}

// Verify returns the person an access token acts for, and when it expires.
func (s *Service) Verify(ctx context.Context, access string) (auth.User, time.Time, error) {
	var u auth.User
	var grantID string
	var expires, lastUsed int64
	now := s.now()
	err := s.DB.QueryRowContext(ctx,
		`SELECT g.id, g.access_expires, g.last_used_at, u.id, u.email FROM oauth_grants g JOIN users u ON u.id = g.user_id
		 WHERE g.access_hash = ? AND g.access_expires > ?`, hash(access), now.Unix()).Scan(&grantID, &expires, &lastUsed, &u.ID, &u.Email)
	if errors.Is(err, sql.ErrNoRows) {
		return auth.User{}, time.Time{}, ErrInvalidToken
	}
	if err != nil {
		return auth.User{}, time.Time{}, err
	}
	if now.Unix()-lastUsed >= int64(usedEvery.Seconds()) {
		if _, err := s.DB.ExecContext(ctx, `UPDATE oauth_grants SET last_used_at = ? WHERE id = ?`, now.Unix(), grantID); err != nil {
			return auth.User{}, time.Time{}, err
		}
	}
	return u, time.Unix(expires, 0), nil
}

// Grants returns the person's connected agents, newest first.
func (s *Service) Grants(ctx context.Context, userID int64) ([]Grant, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT g.id, c.name, g.created_at, g.last_used_at FROM oauth_grants g JOIN oauth_clients c ON c.id = g.client_id
		 WHERE g.user_id = ? ORDER BY g.created_at DESC, g.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Grant{}
	for rows.Next() {
		var g Grant
		if err := rows.Scan(&g.ID, &g.ClientName, &g.CreatedAt, &g.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// Revoke disconnects one of the person's grants, and stops the person's
// unused codes for the same client, so one issued a moment ago can't become
// a new connection.
func (s *Service) Revoke(ctx context.Context, userID int64, grantID string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var clientID string
		err := tx.QueryRowContext(ctx, `DELETE FROM oauth_grants WHERE id = ? AND user_id = ? RETURNING client_id`, grantID, userID).Scan(&clientID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM oauth_codes WHERE user_id = ? AND client_id = ? AND used_at IS NULL`, userID, clientID)
		return err
	})
}

var errRefused = errors.New("oauth: refused; commit the used code")

// inTx runs fn in a transaction. It commits when fn succeeds or returns
// errRefused, and rolls back otherwise.
func (s *Service) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	ferr := fn(tx)
	if ferr != nil && !errors.Is(ferr, errRefused) {
		tx.Rollback()
		return ferr
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return ferr
}

func newTokens() Tokens {
	return Tokens{Access: "lat_" + token(), Refresh: "lrt_" + token(), ExpiresIn: int(AccessTTL.Seconds())}
}

func hash(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

func token() string {
	b := make([]byte, 32)
	rand.Read(b) // never fails; see crypto/rand
	return base64.RawURLEncoding.EncodeToString(b)
}
