package shield

import (
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func newTest(cfg Config) (*Shield, *time.Time) {
	s := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	now := time.Unix(1_000_000, 0)
	s.now = func() time.Time { return now }
	return s, &now
}

func ip(s string) netip.Addr { return netip.MustParseAddr(s) }

func TestBurstBanAndExpiry(t *testing.T) {
	s, now := newTest(Config{BurstLimit: 5, BurstWindow: 10 * time.Second, BanDuration: time.Minute})
	a := ip("1.2.3.4")
	for i := 0; i < 5; i++ {
		if _, blocked := s.check(a); blocked {
			t.Fatalf("blocked at request %d", i)
		}
	}
	if _, blocked := s.check(a); !blocked {
		t.Fatal("6th request should trigger the ban")
	}
	if _, blocked := s.check(ip("1.2.3.5")); blocked {
		t.Error("other IP must not be banned")
	}
	*now = now.Add(59 * time.Second)
	if wait, blocked := s.check(a); !blocked || wait > 2*time.Second {
		t.Errorf("still banned with ~1s left: %v %v", blocked, wait)
	}
	*now = now.Add(2 * time.Second)
	if _, blocked := s.check(a); blocked {
		t.Error("ban should have expired")
	}
}

func TestBurstWindowResets(t *testing.T) {
	s, now := newTest(Config{BurstLimit: 3, BurstWindow: 10 * time.Second, BanDuration: time.Minute})
	a := ip("1.2.3.4")
	for round := 0; round < 3; round++ {
		for i := 0; i < 3; i++ {
			if _, blocked := s.check(a); blocked {
				t.Fatalf("round %d request %d blocked", round, i)
			}
		}
		*now = now.Add(11 * time.Second)
	}
}

func TestAuthFailLimit(t *testing.T) {
	s, _ := newTest(Config{AuthFailLimit: 3, AuthFailWindow: time.Minute, BanDuration: time.Minute})
	a := ip("9.9.9.9")
	for i := 0; i < 3; i++ {
		s.AuthFailed(a)
	}
	if _, blocked := s.check(a); blocked {
		t.Fatal("banned at the limit")
	}
	s.AuthFailed(a)
	if _, blocked := s.check(a); !blocked {
		t.Fatal("not banned past the limit")
	}
}

func TestKeyBlockLastsUntilRetryAfter(t *testing.T) {
	s, now := newTest(Config{})
	s.BlockKey("r1", "h1", 3*time.Second)
	if _, b := s.KeyBlocked("r1", "h1"); !b {
		t.Fatal("not blocked")
	}
	if _, b := s.KeyBlocked("r2", "h1"); b {
		t.Error("other route blocked")
	}
	*now = now.Add(3 * time.Second)
	if _, b := s.KeyBlocked("r1", "h1"); b {
		t.Error("still blocked after Retry-After")
	}
}

func TestCleanupRemovesExpired(t *testing.T) {
	s, now := newTest(Config{BurstLimit: 1, BurstWindow: time.Second, BanDuration: time.Second, AuthFailLimit: 1, AuthFailWindow: time.Second})
	s.check(ip("1.1.1.1"))
	s.check(ip("1.1.1.1")) // ban
	s.AuthFailed(ip("2.2.2.2"))
	s.BlockKey("r", "k", time.Second)
	*now = now.Add(5 * time.Second)
	s.Cleanup()
	if len(s.banned)+len(s.burst)+len(s.fails)+len(s.keys) != 0 {
		t.Errorf("leftovers: %d %d %d %d", len(s.banned), len(s.burst), len(s.fails), len(s.keys))
	}
}

func TestAllowlistExempt(t *testing.T) {
	s, _ := newTest(Config{BurstLimit: 1, BurstWindow: time.Minute, BanDuration: time.Minute,
		Allowlist: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}})
	h := s.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for i := 0; i < 10; i++ {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "10.1.2.3:5555"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("allowlisted request %d: %d", i, rec.Code)
		}
	}
}

func TestClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.1/32"), netip.MustParsePrefix("10.0.0.2/32")}
	s, _ := newTest(Config{TrustedProxies: trusted})
	cases := []struct {
		name, remote string
		xff          []string
		want         string
	}{
		{"untrusted peer ignores XFF", "8.8.8.8:1", []string{"1.1.1.1"}, "8.8.8.8"},
		{"trusted peer, single hop", "10.0.0.1:1", []string{"1.1.1.1"}, "1.1.1.1"},
		{"spoofed left entry ignored", "10.0.0.1:1", []string{"6.6.6.6, 1.1.1.1"}, "1.1.1.1"},
		{"trusted chain skipped", "10.0.0.1:1", []string{"1.1.1.1, 10.0.0.2"}, "1.1.1.1"},
		{"two header lines", "10.0.0.1:1", []string{"6.6.6.6", "1.1.1.1"}, "1.1.1.1"},
		{"no header", "10.0.0.1:1", nil, "10.0.0.1"},
		{"malformed", "10.0.0.1:1", []string{"nonsense"}, "10.0.0.1"},
		{"v4-mapped peer", "[::ffff:10.0.0.1]:1", []string{"1.1.1.1"}, "1.1.1.1"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		for _, v := range c.xff {
			r.Header.Add("X-Forwarded-For", v)
		}
		if got := s.ClientIP(r); got.String() != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestBanIgnoresUserAgent(t *testing.T) {
	s, _ := newTest(Config{BurstLimit: 2, BurstWindow: time.Minute, BanDuration: time.Minute})
	h := s.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	codes := []int{}
	for _, ua := range []string{"a", "b", "c", "", "curl/8"} {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "5.5.5.5:1"
		req.Header.Set("User-Agent", ua)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		codes = append(codes, rec.Code)
	}
	want := []int{200, 200, 429, 429, 429}
	for i := range want {
		if codes[i] != want[i] {
			t.Fatalf("codes %v, want %v", codes, want)
		}
	}
}

func TestListenerCapsConnectionsPerIP(t *testing.T) {
	s, _ := newTest(Config{MaxConnsPerIP: 2})
	base, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := s.Listener(base)
	defer ln.Close()
	accepted := make(chan net.Conn, 8)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			accepted <- c
		}
	}()
	dial := func() net.Conn {
		c, err := net.Dial("tcp", base.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c1, c2, c3 := dial(), dial(), dial()
	defer c1.Close()
	defer c2.Close()
	defer c3.Close()
	s1, s2 := <-accepted, <-accepted
	// The third connection is closed by the listener.
	_ = c3.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := c3.Read(make([]byte, 1)); err != io.EOF {
		t.Errorf("third connection: %v, want EOF (closed)", err)
	}
	if s.cConn.Load() != 1 {
		t.Errorf("conn_rejected = %d", s.cConn.Load())
	}
	// Closing one frees a slot.
	s1.Close()
	time.Sleep(50 * time.Millisecond)
	c4 := dial()
	defer c4.Close()
	select {
	case <-accepted:
	case <-time.After(time.Second):
		t.Error("slot not released after close")
	}
	s2.Close()
}

func TestIPv6TrackedPerSlash64(t *testing.T) {
	s := New(Config{BurstLimit: 3, BurstWindow: time.Minute, BanDuration: time.Minute}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	// Four different addresses in one /64 share one budget.
	var banned bool
	for i, a := range []string{"2001:db8:1:1::1", "2001:db8:1:1::2", "2001:db8:1:1::3", "2001:db8:1:1::4"} {
		_, b := s.check(netip.MustParseAddr(a))
		if i < 3 && b {
			t.Fatalf("banned too early at %d", i)
		}
		banned = b
	}
	if !banned {
		t.Fatal("rotating addresses inside one /64 escaped the burst limit")
	}
	if _, b := s.check(netip.MustParseAddr("2001:db8:1:2::1")); b {
		t.Fatal("a different /64 must not be affected")
	}
}
