package web

import (
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

// maxLimiterKeys bounds a limiter's memory when many addresses send requests.
// Past it, new keys are refused until idle ones are swept.
const maxLimiterKeys = 100_000

// tokenBucket allows burst events per key at once, then refills at burst
// events per window. Unlike a fixed window, it never allows twice the limit
// across a window boundary.
type tokenBucket struct {
	mu        sync.Mutex
	buckets   map[string]*bucket
	lastSweep time.Time
	now       func() time.Time // replaced in tests
}

type bucket struct {
	tokens float64
	last   time.Time
}

func (l *tokenBucket) allow(key string, burst int, window time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.refill(key, burst, window)
	if b == nil || b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// giveBack returns a token that allow took, up to burst.
func (l *tokenBucket) giveBack(key string, burst int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if b, ok := l.buckets[key]; ok {
		b.tokens = min(float64(burst), b.tokens+1)
	}
}

// refill returns key's bucket brought up to date, or nil when the limiter
// is full and key is new. The caller holds l.mu.
func (l *tokenBucket) refill(key string, burst int, window time.Duration) *bucket {
	now := time.Now()
	if l.now != nil {
		now = l.now()
	}
	if l.buckets == nil {
		l.buckets = map[string]*bucket{}
		l.lastSweep = now
	}
	rate := float64(burst) / window.Seconds()
	if now.Sub(l.lastSweep) >= time.Minute {
		// A bucket idle for a whole window is full again, the same as no bucket.
		for k, b := range l.buckets {
			if now.Sub(b.last) >= window {
				delete(l.buckets, k)
			}
		}
		l.lastSweep = now
	}
	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= maxLimiterKeys {
			return nil
		}
		b = &bucket{tokens: float64(burst), last: now}
		l.buckets[key] = b
	}
	b.tokens = min(float64(burst), b.tokens+now.Sub(b.last).Seconds()*rate)
	b.last = now
	return b
}

// clientIP returns the key that per-IP limits count against. Behind a proxy,
// ClientIPHeader names the header the proxy sets, such as Fly-Client-IP;
// without it, the connection's address is used. IPv6 addresses count by their
// /64, because one subscriber usually holds a whole /64.
func (s *Server) clientIP(r *http.Request) string {
	raw := ""
	if s.ClientIPHeader != "" {
		raw = r.Header.Get(s.ClientIPHeader)
	} else if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		raw = host
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		// Behind the proxy, a missing or malformed header shares one bucket,
		// so it can't be used to dodge the limits.
		return "unknown"
	}
	addr = addr.Unmap()
	if addr.Is6() {
		p, _ := addr.Prefix(64)
		return p.String()
	}
	return addr.String()
}
