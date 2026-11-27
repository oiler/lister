// Package mail sends lister's emails: through Resend in production, or to a
// log in dev mode.
package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"lister/internal/auth"
)

// ResendURL is Resend's send endpoint.
const ResendURL = "https://api.resend.com/emails"

// Resend sends email through Resend's HTTP API.
type Resend struct {
	APIKey string
	From   string       // for example "lister <signin@uselister.com>"
	URL    string       // ResendURL unless a test replaces it
	Client *http.Client // nil uses a client with a short timeout
}

var defaultClient = &http.Client{Timeout: 8 * time.Second}

type resendRequest struct {
	From    string            `json:"from"`
	To      []string          `json:"to"`
	Subject string            `json:"subject"`
	Text    string            `json:"text"`
	Headers map[string]string `json:"headers,omitempty"`
}

// Send posts one email to Resend. Errors never include the API key or the
// email body, so they're safe to log.
func (r *Resend) Send(ctx context.Context, m auth.Email) error {
	for _, v := range []string{m.To, m.Subject} {
		// Resend builds the headers, but a newline here is never legitimate.
		if strings.ContainsAny(v, "\r\n") {
			return fmt.Errorf("mail: newline in address or subject")
		}
	}
	payload, err := json.Marshal(resendRequest{From: r.From, To: []string{m.To}, Subject: m.Subject, Text: m.Body, Headers: m.Headers})
	if err != nil {
		return err
	}
	url := r.URL
	if url == "" {
		url = ResendURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.APIKey)
	req.Header.Set("Content-Type", "application/json")
	client := r.Client
	if client == nil {
		client = defaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("mail: resend: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		// Log only the error's name, such as validation_error. Its message
		// can echo the recipient's address.
		var e struct {
			Name string `json:"name"`
		}
		json.NewDecoder(io.LimitReader(resp.Body, 4<<10)).Decode(&e)
		return fmt.Errorf("mail: resend returned %d %q", resp.StatusCode, e.Name)
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	return nil
}

// Log writes emails to W instead of sending them. Dev mode only: it prints
// sign-in codes and links.
type Log struct{ W io.Writer }

func (l Log) Send(_ context.Context, m auth.Email) error {
	var h strings.Builder
	for k, v := range m.Headers {
		fmt.Fprintf(&h, "%s: %s\n", k, v)
	}
	_, err := fmt.Fprintf(l.W, "\n--- email to %s: %s ---\n%s%s---\n", m.To, m.Subject, h.String(), m.Body)
	return err
}
