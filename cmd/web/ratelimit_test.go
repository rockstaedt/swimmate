package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rockstaedt/swimmate/internal/models"
	"github.com/rockstaedt/swimmate/internal/testutils"
	"github.com/stretchr/testify/assert"
)

func TestLoginLimiter(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	l := newLoginLimiter(3, 15*time.Minute)
	l.now = func() time.Time { return now }

	for i := 0; i < 2; i++ {
		l.Fail("1.2.3.4")
	}
	assert.False(t, l.Blocked("1.2.3.4"), "below the limit")

	l.Fail("1.2.3.4")
	assert.True(t, l.Blocked("1.2.3.4"), "limit reached")
	assert.False(t, l.Blocked("5.6.7.8"), "other clients are unaffected")

	now = now.Add(15 * time.Minute)
	assert.False(t, l.Blocked("1.2.3.4"), "window expired")

	l.Fail("1.2.3.4")
	l.Reset("1.2.3.4")
	assert.Empty(t, l.failures, "reset forgets the client")
}

func TestLoginLimiterPrunesExpiredEntries(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	l := newLoginLimiter(3, time.Minute)
	l.now = func() time.Time { return now }

	l.Fail("1.1.1.1")
	now = now.Add(2 * time.Minute)
	l.Fail("2.2.2.2")

	assert.NotContains(t, l.failures, "1.1.1.1")
	assert.Contains(t, l.failures, "2.2.2.2")
}

func TestClientIP(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		forwarded  string
		want       string
	}{
		{"direct client", "203.0.113.5:4000", "", "203.0.113.5"},
		{"direct client cannot spoof header", "203.0.113.5:4000", "1.1.1.1", "203.0.113.5"},
		{"local proxy", "127.0.0.1:5000", "198.51.100.7", "198.51.100.7"},
		{"local proxy uses last entry", "127.0.0.1:5000", "1.1.1.1, 198.51.100.7", "198.51.100.7"},
		{"local proxy ipv6", "[::1]:5000", "198.51.100.7", "198.51.100.7"},
		{"local request without header", "127.0.0.1:5000", "", "127.0.0.1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/authenticate", nil)
			r.RemoteAddr = tt.remoteAddr
			if tt.forwarded != "" {
				r.Header.Set("X-Forwarded-For", tt.forwarded)
			}
			assert.Equal(t, tt.want, clientIP(r))
		})
	}
}

func TestAuthenticateBlocksAfterTooManyFailures(t *testing.T) {
	app := newTestApplication()
	app.templateCache["login.tmpl"] = createTestTemplate("base", `{{define "base"}}Login{{end}}`)
	calls := 0
	app.users = &testutils.MockUserModel{
		AuthenticateFunc: func(username, password string) (int, error) {
			calls++
			if password == "right" {
				return 1, nil
			}
			return 0, models.ErrInvalidCredentials
		},
	}

	post := func(password string) int {
		form := url.Values{"username": {"user"}, "password": {password}}
		r := httptest.NewRequest(http.MethodPost, "/authenticate", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		ctx, _ := app.sessionManager.Load(r.Context(), "")
		rr := httptest.NewRecorder()
		app.authenticate(rr, r.WithContext(ctx))
		return rr.Code
	}

	for i := 0; i < maxFailedLogins; i++ {
		assert.Equal(t, http.StatusOK, post("wrong"))
	}

	assert.Equal(t, http.StatusTooManyRequests, post("right"), "even the right password is refused while blocked")
	assert.Equal(t, maxFailedLogins, calls, "blocked attempts do not check the password")
}
