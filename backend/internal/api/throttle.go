package api

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"gatewayx/internal/httpx"
)

// Limits for the unauthenticated auth endpoints (review finding H-1).
const (
	authIPLimit       = 30 // login + signup requests per IP per authIPWindow
	authIPWindow      = time.Minute
	authFailLimit     = 10 // failed logins per email per authFailWindow
	authFailWindow    = 15 * time.Minute
	maxConcurrentHash = 4 // argon2 uses 64 MiB each: bound memory of the shared process
	hashWait          = 2 * time.Second
	maxThrottleKeys   = 100_000
)

type throttleWin struct {
	start time.Time
	n     int
}

// authThrottle bounds login/signup attempts and concurrent password hashes.
type authThrottle struct {
	mu   sync.Mutex
	now  func() time.Time
	ip   map[string]*throttleWin
	fail map[string]*throttleWin
	sem  chan struct{}

	ipLimit, failLimit int
}

func newAuthThrottle() *authThrottle {
	return &authThrottle{
		now: time.Now, ip: map[string]*throttleWin{}, fail: map[string]*throttleWin{},
		sem: make(chan struct{}, maxConcurrentHash), ipLimit: authIPLimit, failLimit: authFailLimit,
	}
}

// sweep drops expired windows once a table is full. Caller holds mu.
func sweep(m map[string]*throttleWin, win time.Duration, now time.Time) {
	for k, w := range m {
		if now.Sub(w.start) >= win {
			delete(m, k)
		}
	}
}

// allowIP counts one attempt from ip and reports whether it is within the limit.
func (t *authThrottle) allowIP(ip string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	w := t.ip[ip]
	if w == nil {
		if len(t.ip) >= maxThrottleKeys {
			if sweep(t.ip, authIPWindow, now); len(t.ip) >= maxThrottleKeys {
				return true // table full of live entries: fail open rather than lock everyone out
			}
		}
		w = &throttleWin{start: now}
		t.ip[ip] = w
	} else if now.Sub(w.start) >= authIPWindow {
		w.start, w.n = now, 0
	}
	w.n++
	return w.n <= t.ipLimit
}

// emailLocked reports whether the email has too many recent failed logins.
func (t *authThrottle) emailLocked(email string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	w := t.fail[email]
	return w != nil && t.now().Sub(w.start) < authFailWindow && w.n >= t.failLimit
}

func (t *authThrottle) recordFailure(email string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	w := t.fail[email]
	if w == nil {
		if len(t.fail) >= maxThrottleKeys {
			if sweep(t.fail, authFailWindow, now); len(t.fail) >= maxThrottleKeys {
				return
			}
		}
		w = &throttleWin{start: now}
		t.fail[email] = w
	} else if now.Sub(w.start) >= authFailWindow {
		w.start, w.n = now, 0
	}
	w.n++
}

func (t *authThrottle) clearFailures(email string) {
	t.mu.Lock()
	delete(t.fail, email)
	t.mu.Unlock()
}

// acquire takes one password-hash slot, waiting briefly. ok=false means busy.
func (t *authThrottle) acquire(ctx context.Context) (release func(), ok bool) {
	tm := time.NewTimer(hashWait)
	defer tm.Stop()
	select {
	case t.sem <- struct{}{}:
		return func() { <-t.sem }, true
	case <-tm.C:
	case <-ctx.Done():
	}
	return nil, false
}

// ipAllowed writes the 429 and reports false when the caller's IP is over its limit.
func (s *Server) ipAllowed(w http.ResponseWriter, r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if s.thr.allowIP(host) {
		return true
	}
	tooMany(w)
	return false
}

func tooMany(w http.ResponseWriter) {
	w.Header().Set("Retry-After", strconv.Itoa(int(authIPWindow.Seconds())))
	httpx.Error(w, http.StatusTooManyRequests, "too many attempts, try again later")
}
