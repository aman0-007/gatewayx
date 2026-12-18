// Package shield is the L7 abuse protection in front of the data plane
// (SPEC section 7): per-IP connection caps, burst limits with temporary bans
// held in an in-memory (L1) blocklist, failed-auth limits and local blocks for
// rate-limited API keys. Nothing here touches Redis or the database.
package shield

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gatewayx/internal/httpx"
	"gatewayx/internal/logger"
)

// Config holds the thresholds. Zero values disable the matching check.
type Config struct {
	MaxConnsPerIP  int
	BurstLimit     int // requests per BurstWindow before a ban
	BurstWindow    time.Duration
	BanDuration    time.Duration
	AuthFailLimit  int // failed auth attempts per AuthFailWindow before a ban
	AuthFailWindow time.Duration
	TrustedProxies []netip.Prefix // peers allowed to set X-Forwarded-For
	Allowlist      []netip.Prefix // clients exempt from all shield limits
}

// maxTracked bounds each per-IP table so spoofed sources can't exhaust memory.
const maxTracked = 200_000

type window struct {
	start time.Time
	n     int
}

// Shield is safe for concurrent use.
type Shield struct {
	cfg Config
	log *slog.Logger
	now func() time.Time

	mu     sync.Mutex
	banned map[netip.Addr]time.Time // ip -> ban expiry (the L1 blocklist)
	burst  map[netip.Addr]*window
	fails  map[netip.Addr]*window
	keys   map[string]time.Time // routeID+keyHash -> blocked until

	connMu sync.Mutex
	conns  map[netip.Addr]int // open connections per peer IP

	// Drop counters, logged once a minute. Deliberately not exposed by an API.
	cConn, cBanned, cBursts, cAuthBans, cKeyBlocked, cUntracked atomic.Int64
}

func New(cfg Config, log *slog.Logger) *Shield {
	return &Shield{
		cfg: cfg, log: log, now: time.Now,
		banned: map[netip.Addr]time.Time{}, burst: map[netip.Addr]*window{},
		fails: map[netip.Addr]*window{}, keys: map[string]time.Time{}, conns: map[netip.Addr]int{},
	}
}

// Start runs the background cleanup and the per-minute summary until ctx ends.
func (s *Shield) Start(ctx context.Context) {
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				s.Cleanup()
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				s.LogSummary()
			case <-ctx.Done():
				return
			}
		}
	}()
}

// LogSummary logs and resets the drop counters.
func (s *Shield) LogSummary() {
	s.log.Info("shield summary (last minute)",
		"conn_rejected", s.cConn.Swap(0), "banned_requests", s.cBanned.Swap(0),
		"burst_bans", s.cBursts.Swap(0), "auth_fail_bans", s.cAuthBans.Swap(0),
		"key_blocked", s.cKeyBlocked.Swap(0), "untracked", s.cUntracked.Swap(0))
}

// Cleanup drops expired bans, counters and key blocks.
func (s *Shield) Cleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanupLocked(s.now())
}

func (s *Shield) cleanupLocked(now time.Time) {
	for ip, until := range s.banned {
		if !now.Before(until) {
			delete(s.banned, ip)
		}
	}
	for ip, w := range s.burst {
		if now.Sub(w.start) >= s.cfg.BurstWindow {
			delete(s.burst, ip)
		}
	}
	for ip, w := range s.fails {
		if now.Sub(w.start) >= s.cfg.AuthFailWindow {
			delete(s.fails, ip)
		}
	}
	for k, until := range s.keys {
		if !now.Before(until) {
			delete(s.keys, k)
		}
	}
}

func inAny(ps []netip.Prefix, ip netip.Addr) bool {
	for _, p := range ps {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// limitKey is the table key for an IP: IPv6 clients are tracked per /64, since
// one subscriber normally owns a whole /64 and could otherwise rotate addresses.
func limitKey(ip netip.Addr) netip.Addr {
	if ip.Is6() && !ip.Is4In6() {
		return netip.PrefixFrom(ip, 64).Masked().Addr()
	}
	return ip
}

func (s *Shield) allowlisted(ip netip.Addr) bool { return inAny(s.cfg.Allowlist, ip) }

// ClientIP returns the connection IP, or the client address from
// X-Forwarded-For when the connection comes from a trusted proxy. The header
// is read right to left, skipping trusted proxies; spoofed left-hand entries
// are never reached.
func (s *Shield) ClientIP(r *http.Request) netip.Addr {
	peer := remoteIP(r.RemoteAddr)
	if !peer.IsValid() || !inAny(s.cfg.TrustedProxies, peer) {
		return peer
	}
	var hops []string
	for _, v := range r.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(v, ",")...)
	}
	for i := len(hops) - 1; i >= 0; i-- {
		ip, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			return peer // malformed chain: don't guess
		}
		ip = ip.Unmap()
		if !inAny(s.cfg.TrustedProxies, ip) {
			return ip
		}
	}
	return peer
}

func remoteIP(addr string) netip.Addr {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	return ip.Unmap()
}

type ctxKey struct{}

// IPFrom returns the client IP resolved by Middleware.
func IPFrom(ctx context.Context) (netip.Addr, bool) {
	ip, ok := ctx.Value(ctxKey{}).(netip.Addr)
	return ip, ok
}

// Middleware rejects banned IPs from memory, counts requests per IP and bans
// bursts. It decides on the client IP only; the User-Agent is never used.
func (s *Shield) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := s.ClientIP(r)
		logger.MetaFrom(r.Context()).ClientIP = ip
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, ip))
		if ip.IsValid() && !s.allowlisted(ip) {
			if wait, blocked := s.check(ip); blocked {
				w.Header().Set("Retry-After", retrySecs(wait))
				httpx.Error(w, http.StatusTooManyRequests, "temporarily blocked")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// check records one request and reports whether the IP is banned.
func (s *Shield) check(ip netip.Addr) (time.Duration, bool) {
	ip = limitKey(ip)
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if until, ok := s.banned[ip]; ok {
		if now.Before(until) {
			s.cBanned.Add(1)
			return until.Sub(now), true
		}
		delete(s.banned, ip)
	}
	if s.cfg.BurstLimit <= 0 {
		return 0, false
	}
	w := s.burst[ip]
	if w == nil {
		if len(s.burst) >= maxTracked {
			s.cleanupLocked(now)
		}
		if len(s.burst) >= maxTracked {
			s.cUntracked.Add(1)
			return 0, false
		}
		w = &window{start: now}
		s.burst[ip] = w
	} else if now.Sub(w.start) >= s.cfg.BurstWindow {
		w.start, w.n = now, 0
	}
	w.n++
	if w.n > s.cfg.BurstLimit {
		s.banLocked(ip, now)
		delete(s.burst, ip)
		s.cBursts.Add(1)
		return s.cfg.BanDuration, true
	}
	return 0, false
}

func (s *Shield) banLocked(ip netip.Addr, now time.Time) {
	if len(s.banned) >= maxTracked {
		s.cUntracked.Add(1)
		return
	}
	s.banned[ip] = now.Add(s.cfg.BanDuration)
}

// AuthFailed records a failed authentication attempt from ip and bans the IP
// once it exceeds the limit.
func (s *Shield) AuthFailed(ip netip.Addr) {
	if s == nil || s.cfg.AuthFailLimit <= 0 || !ip.IsValid() || s.allowlisted(ip) {
		return
	}
	ip = limitKey(ip)
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.fails[ip]
	if w == nil {
		if len(s.fails) >= maxTracked {
			s.cleanupLocked(now)
		}
		if len(s.fails) >= maxTracked {
			s.cUntracked.Add(1)
			return
		}
		w = &window{start: now}
		s.fails[ip] = w
	} else if now.Sub(w.start) >= s.cfg.AuthFailWindow {
		w.start, w.n = now, 0
	}
	w.n++
	if w.n > s.cfg.AuthFailLimit {
		s.banLocked(ip, now)
		delete(s.fails, ip)
		s.cAuthBans.Add(1)
	}
}

// BlockKey blocks an API key on a route locally until its Retry-After passes.
func (s *Shield) BlockKey(routeID, keyHash string, wait time.Duration) {
	if s == nil || wait <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.keys) >= maxTracked {
		s.cUntracked.Add(1)
		return
	}
	s.keys[routeID+"|"+keyHash] = s.now().Add(wait)
}

// KeyBlocked reports the remaining local block for an API key on a route.
func (s *Shield) KeyBlocked(routeID, keyHash string) (time.Duration, bool) {
	if s == nil {
		return 0, false
	}
	k := routeID + "|" + keyHash
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	until, ok := s.keys[k]
	if !ok {
		return 0, false
	}
	if !now.Before(until) {
		delete(s.keys, k)
		return 0, false
	}
	s.cKeyBlocked.Add(1)
	return until.Sub(now), true
}

func retrySecs(d time.Duration) string {
	n := int((d + time.Second - 1) / time.Second)
	if n < 1 {
		n = 1
	}
	return strconv.Itoa(n)
}

// RetrySecs formats a wait as a Retry-After value (whole seconds, at least 1).
func RetrySecs(d time.Duration) string { return retrySecs(d) }

// Listener caps open connections per peer IP. Connections from trusted proxies
// and allowlisted addresses are exempt (they carry many clients).
func (s *Shield) Listener(l net.Listener) net.Listener {
	if s.cfg.MaxConnsPerIP <= 0 {
		return l
	}
	return &limitListener{Listener: l, s: s}
}

type limitListener struct {
	net.Listener
	s *Shield
}

func (l *limitListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		ip := remoteIP(c.RemoteAddr().String())
		if !ip.IsValid() || inAny(l.s.cfg.TrustedProxies, ip) || l.s.allowlisted(ip) {
			return c, nil
		}
		ip = limitKey(ip)
		l.s.connMu.Lock()
		if l.s.conns[ip] >= l.s.cfg.MaxConnsPerIP {
			l.s.connMu.Unlock()
			l.s.cConn.Add(1)
			_ = c.Close()
			continue
		}
		l.s.conns[ip]++
		l.s.connMu.Unlock()
		return &countedConn{Conn: c, release: func() {
			l.s.connMu.Lock()
			if l.s.conns[ip]--; l.s.conns[ip] <= 0 {
				delete(l.s.conns, ip)
			}
			l.s.connMu.Unlock()
		}}, nil
	}
}

type countedConn struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *countedConn) Close() error {
	c.once.Do(c.release)
	return c.Conn.Close()
}
