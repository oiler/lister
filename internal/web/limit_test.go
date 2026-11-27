package web

import (
	"fmt"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTokenBucketRefills(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := &tokenBucket{now: func() time.Time { return now }}
	for i := 0; i < 3; i++ {
		if !l.allow("a", 3, 3*time.Minute) {
			t.Fatalf("event %d refused", i)
		}
	}
	if l.allow("a", 3, 3*time.Minute) {
		t.Fatal("fourth event allowed at once")
	}
	if !l.allow("b", 3, 3*time.Minute) {
		t.Fatal("another key refused")
	}
	now = now.Add(time.Minute) // one token back
	if !l.allow("a", 3, 3*time.Minute) {
		t.Fatal("refilled token refused")
	}
	if l.allow("a", 3, 3*time.Minute) {
		t.Fatal("more than one token refilled")
	}
}

func TestTokenBucketNoDoubleBurstAtBoundary(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := &tokenBucket{now: func() time.Time { return now }}
	n := 0
	for i := 0; i < 20; i++ {
		if l.allow("a", 10, 15*time.Minute) {
			n++
		}
	}
	now = now.Add(15*time.Minute - time.Second)
	for i := 0; i < 20; i++ {
		if l.allow("a", 10, 15*time.Minute) {
			n++
		}
	}
	// A fixed window that reset here would allow 20.
	if n > 19 {
		t.Fatalf("allowed %d events in under one window", n)
	}
}

func TestTokenBucketSweepsIdleKeys(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := &tokenBucket{now: func() time.Time { return now }}
	l.allow("a", 1, time.Minute)
	now = now.Add(2 * time.Minute)
	l.allow("b", 1, time.Minute)
	if _, ok := l.buckets["a"]; ok {
		t.Fatal("idle key kept")
	}
}

func TestTokenBucketRefusesNewKeysWhenFull(t *testing.T) {
	l := &tokenBucket{}
	l.allow("seed", 1, time.Hour)
	for i := len(l.buckets); i < maxLimiterKeys; i++ {
		l.buckets[fmt.Sprint(i)] = &bucket{tokens: 1, last: time.Now()}
	}
	if l.allow("new", 1, time.Hour) {
		t.Fatal("new key allowed past maxLimiterKeys")
	}
	if !l.allow(fmt.Sprint(1), 1, time.Hour) {
		t.Fatal("existing key refused")
	}
}

func TestClientIP(t *testing.T) {
	cases := []struct {
		header, value, remote, want string
	}{
		{"", "", "203.0.113.7:5000", "203.0.113.7"},
		{"", "", "[2001:db8:1:2:3:4:5:6]:5000", "2001:db8:1:2::/64"},
		{"Fly-Client-IP", "198.51.100.9", "10.0.0.1:5000", "198.51.100.9"},
		{"Fly-Client-IP", "2001:db8:aa:bb:1::2", "10.0.0.1:5000", "2001:db8:aa:bb::/64"},
		{"Fly-Client-IP", "::ffff:198.51.100.9", "10.0.0.1:5000", "198.51.100.9"},
		{"Fly-Client-IP", "", "10.0.0.1:5000", "unknown"},
		{"Fly-Client-IP", "not-an-ip", "10.0.0.1:5000", "unknown"},
		// Without a configured header, a client's Fly-Client-IP is ignored.
		{"", "198.51.100.9", "203.0.113.7:5000", "203.0.113.7"},
	}
	for _, c := range cases {
		s := &Server{ClientIPHeader: c.header}
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.value != "" {
			r.Header.Set("Fly-Client-IP", c.value)
		}
		if got := s.clientIP(r); got != c.want {
			t.Errorf("header %q value %q: got %q, want %q", c.header, c.value, got, c.want)
		}
	}
}
