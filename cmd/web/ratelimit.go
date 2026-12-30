package main

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	maxFailedLogins    = 5
	failedLoginsWindow = 15 * time.Minute
)

// loginLimiter counts failed logins per client and blocks a client after
// too many failures within a time window.
type loginLimiter struct {
	mu       sync.Mutex
	max      int
	window   time.Duration
	now      func() time.Time
	failures map[string]failureCount
}

type failureCount struct {
	count int
	start time.Time
}

func newLoginLimiter(max int, window time.Duration) *loginLimiter {
	return &loginLimiter{
		max:      max,
		window:   window,
		now:      time.Now,
		failures: make(map[string]failureCount),
	}
}

// Blocked reports whether the client has used up its failed attempts.
func (l *loginLimiter) Blocked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	f, ok := l.current(key)
	return ok && f.count >= l.max
}

// Fail records a failed login for the client.
func (l *loginLimiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	f, ok := l.current(key)
	if !ok {
		f = failureCount{start: l.now()}
	}
	f.count++
	l.failures[key] = f

	l.prune()
}

// Reset forgets the failed logins of the client.
func (l *loginLimiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	delete(l.failures, key)
}

// current returns the client's failures if its window is still open.
func (l *loginLimiter) current(key string) (failureCount, bool) {
	f, ok := l.failures[key]
	if !ok || l.now().Sub(f.start) >= l.window {
		return failureCount{}, false
	}
	return f, true
}

// prune drops expired entries so the map cannot grow without bound.
func (l *loginLimiter) prune() {
	for key, f := range l.failures {
		if l.now().Sub(f.start) >= l.window {
			delete(l.failures, key)
		}
	}
}

// clientIP returns the IP of the client. When the request comes from a
// proxy on the same host (Caddy in production), the last address in
// X-Forwarded-For is used: that is the one the proxy itself added.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}

	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return host
	}

	forwarded := r.Header.Get("X-Forwarded-For")
	if forwarded == "" {
		return host
	}

	parts := strings.Split(forwarded, ",")
	if last := strings.TrimSpace(parts[len(parts)-1]); last != "" {
		return last
	}
	return host
}
