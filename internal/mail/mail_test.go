package mail

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"lister/internal/auth"
)

func TestResendSendsJSONWithKey(t *testing.T) {
	var got resendRequest
	var authz, ctype string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authz, ctype = r.Header.Get("Authorization"), r.Header.Get("Content-Type")
		json.NewDecoder(r.Body).Decode(&got)
		w.Write([]byte(`{"id":"x"}`))
	}))
	defer ts.Close()
	r := &Resend{APIKey: "re_key", From: "lister <a@example.com>", URL: ts.URL}
	err := r.Send(context.Background(), auth.Email{To: "b@example.com", Subject: "Hi", Body: "body", Headers: map[string]string{"List-Unsubscribe": "<https://x/u>"}})
	if err != nil {
		t.Fatal(err)
	}
	if authz != "Bearer re_key" || ctype != "application/json" {
		t.Fatalf("headers: %q %q", authz, ctype)
	}
	if got.From != r.From || len(got.To) != 1 || got.To[0] != "b@example.com" || got.Subject != "Hi" || got.Text != "body" || got.Headers["List-Unsubscribe"] != "<https://x/u>" {
		t.Fatalf("payload: %+v", got)
	}
}

func TestResendErrorOmitsKeyAndAddress(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"name":"validation_error","message":"b@example.com is not allowed"}`))
	}))
	defer ts.Close()
	err := (&Resend{APIKey: "re_secret", From: "a@example.com", URL: ts.URL}).Send(context.Background(), auth.Email{To: "b@example.com", Subject: "s", Body: "b"})
	if err == nil || !strings.Contains(err.Error(), "403") || !strings.Contains(err.Error(), "validation_error") ||
		strings.Contains(err.Error(), "re_secret") || strings.Contains(err.Error(), "b@example.com") {
		t.Fatalf("err = %v", err)
	}
}

func TestResendRejectsNewlines(t *testing.T) {
	called := false
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	defer ts.Close()
	r := &Resend{APIKey: "k", From: "a@example.com", URL: ts.URL}
	for _, e := range []auth.Email{
		{To: "b@example.com\r\nBcc: c@example.com", Subject: "s"},
		{To: "b@example.com", Subject: "s\nBcc: c@example.com"},
	} {
		if err := r.Send(context.Background(), e); err == nil {
			t.Fatalf("accepted %+v", e)
		}
	}
	if called {
		t.Fatal("sent a request")
	}
}
