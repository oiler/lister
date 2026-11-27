package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
)

// event logs a security event. The client's address and the email, when
// known, are hashed with LogKey, so the log holds no plain addresses but
// repeats of one address still show.
func (s *Server) event(r *http.Request, name, email string) {
	args := []any{"event", name, "ip", hashed(s.LogKey, s.clientIP(r))}
	if email != "" {
		args = append(args, "email", hashed(s.LogKey, email))
	}
	s.Log.Warn("security event", args...)
}

// hashed returns the first 16 hex characters of value's HMAC-SHA-256 under key.
func hashed(key []byte, value string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(value))
	return hex.EncodeToString(m.Sum(nil))[:16]
}
