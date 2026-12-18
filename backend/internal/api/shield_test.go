package api_test

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gatewayx/internal/database/db"
	"gatewayx/internal/httpx"
	"gatewayx/internal/keycache"
	"gatewayx/internal/ratelimit"
	"gatewayx/internal/shield"
)

type countKeys struct {
	in *keycache.Cache
	n  atomic.Int64
}

func (c *countKeys) Get(ctx context.Context, h string) (keycache.Entry, error) {
	c.n.Add(1)
	return c.in.Get(ctx, h)
}

type countLim struct {
	in *ratelimit.Limiter
	n  atomic.Int64
}

func (c *countLim) Allow(ctx context.Context, route, key string, limit int) ratelimit.Result {
	c.n.Add(1)
	return c.in.Allow(ctx, route, key, limit)
}

func newShield(cfg shield.Config) *shield.Shield {
	return shield.New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

type shieldEnv struct {
	e    *env
	c    *client
	up   *upstream
	slug string
	key  string
	keys *countKeys
	lim  *countLim
}

func newShieldEnv(t *testing.T, extra map[string]any) *shieldEnv {
	e := setup(t, true)
	c := e.newClient(t)
	slug := "s" + rnd()
	c.signup(slug)
	up := newUpstream(t)
	route := c.mkRouteWith("/s", up.URL, extra)
	return &shieldEnv{e: e, c: c, up: up, slug: slug, key: c.mkKey(route, nil),
		keys: &countKeys{in: keycache.New(e.rdb, db.New(e.pool), 50*time.Millisecond)},
		lim:  &countLim{in: ratelimit.New(e.rdb, 50*time.Millisecond)}}
}

func (s *shieldEnv) srv(t *testing.T, sh *shield.Shield) *httptest.Server {
	return s.e.newFull(t, fullOpts{sh: sh, keys: s.keys, lim: s.lim, noCache: true})
}

func TestShieldBurstBanRejectsFromMemoryAndExpires(t *testing.T) {
	s := newShieldEnv(t, nil)
	sh := newShield(shield.Config{BurstLimit: 5, BurstWindow: 10 * time.Second, BanDuration: 600 * time.Millisecond})
	srv := s.srv(t, sh)
	url := srv.URL + "/" + s.slug + "/s/test"
	for i := 0; i < 5; i++ {
		if st, _, _ := get(t, "GET", url, s.key, nil); st != 200 {
			t.Fatalf("request %d: %d", i, st)
		}
	}
	if st, _, _ := get(t, "GET", url, s.key, nil); st != 429 {
		t.Fatalf("burst request: %d, want 429", st)
	}
	k, l := s.keys.n.Load(), s.lim.n.Load()
	for i, ua := range []string{"a", "b", "", "Mozilla/5.0", "curl"} {
		st, h, _ := get(t, "GET", url, s.key, map[string]string{"User-Agent": ua})
		if st != 429 || h.Get("Retry-After") == "" {
			t.Errorf("banned request %d: %d Retry-After=%q", i, st, h.Get("Retry-After"))
		}
	}
	if s.keys.n.Load() != k || s.lim.n.Load() != l {
		t.Error("banned requests touched the key cache / limiter (Redis)")
	}
	time.Sleep(700 * time.Millisecond)
	if st, _, _ := get(t, "GET", url, s.key, nil); st != 200 {
		t.Errorf("after the ban expired: %d, want 200", st)
	}
}

func TestShieldXForwardedFor(t *testing.T) {
	t.Run("ignored from untrusted source", func(t *testing.T) {
		s := newShieldEnv(t, nil)
		srv := s.srv(t, newShield(shield.Config{BurstLimit: 5, BurstWindow: 10 * time.Second, BanDuration: time.Minute}))
		url := srv.URL + "/" + s.slug + "/s/test"
		var banned int
		for i := 0; i < 10; i++ {
			// A different spoofed address each time must not dodge the limit.
			st, _, _ := get(t, "GET", url, s.key, map[string]string{"X-Forwarded-For": "9.9.9." + itoa(i)})
			if st == 429 {
				banned++
			}
		}
		if banned == 0 {
			t.Error("spoofed X-Forwarded-For avoided the burst limit")
		}
	})
	t.Run("honored from trusted proxy", func(t *testing.T) {
		s := newShieldEnv(t, nil)
		srv := s.srv(t, newShield(shield.Config{BurstLimit: 5, BurstWindow: 10 * time.Second, BanDuration: time.Minute,
			TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}))
		url := srv.URL + "/" + s.slug + "/s/test"
		var last int
		for i := 0; i < 8; i++ {
			last, _, _ = get(t, "GET", url, s.key, map[string]string{"X-Forwarded-For": "7.7.7.7"})
		}
		if last != 429 {
			t.Errorf("client 7.7.7.7 not banned: %d", last)
		}
		if st, _, _ := get(t, "GET", url, s.key, map[string]string{"X-Forwarded-For": "8.8.8.8"}); st != 200 {
			t.Errorf("a different client behind the proxy was affected: %d", st)
		}
		if st, _, _ := get(t, "GET", url, s.key, nil); st != 200 {
			t.Errorf("the proxy's own IP was affected: %d", st)
		}
	})
}

func TestShieldFailedAuthLimit(t *testing.T) {
	s := newShieldEnv(t, nil)
	srv := s.srv(t, newShield(shield.Config{AuthFailLimit: 3, AuthFailWindow: time.Minute, BanDuration: time.Minute}))
	url := srv.URL + "/" + s.slug + "/s/test"
	for i := 0; i < 4; i++ {
		if st, _, _ := get(t, "GET", url, "gwx_live_wrong", nil); st != 401 {
			t.Fatalf("attempt %d: %d, want 401", i, st)
		}
	}
	st, h, _ := get(t, "GET", url, s.key, nil)
	if st != 429 || h.Get("Retry-After") == "" {
		t.Errorf("after too many failures even a valid key is blocked: got %d", st)
	}
}

func TestShieldRateLimitedKeyBlockedLocally(t *testing.T) {
	s := newShieldEnv(t, map[string]any{"rate_limit_rpm": 2})
	srv := s.srv(t, newShield(shield.Config{}))
	url := srv.URL + "/" + s.slug + "/s/test"
	var got []int
	for i := 0; i < 3; i++ {
		st, _, _ := get(t, "GET", url, s.key, nil)
		got = append(got, st)
	}
	if got[0] != 200 || got[1] != 200 || got[2] != 429 {
		t.Fatalf("statuses %v", got)
	}
	k, l := s.keys.n.Load(), s.lim.n.Load()
	for i := 0; i < 10; i++ {
		st, h, _ := get(t, "GET", url, s.key, nil)
		if st != 429 || h.Get("Retry-After") == "" {
			t.Fatalf("blocked request: %d Retry-After=%q", i, h.Get("Retry-After"))
		}
	}
	if s.keys.n.Load() != k || s.lim.n.Load() != l {
		t.Error("a locally blocked key still hit Redis")
	}
}

func TestShieldKeepsEarlyBurstBehaviour(t *testing.T) {
	// Default-like thresholds: 100 quick requests on a 60/min route give 60 x 200 and 40 x 429.
	s := newShieldEnv(t, map[string]any{"rate_limit_rpm": 60})
	srv := s.srv(t, newShield(shield.Config{MaxConnsPerIP: 200, BurstLimit: 500, BurstWindow: 10 * time.Second,
		BanDuration: time.Minute, AuthFailLimit: 30, AuthFailWindow: time.Minute}))
	url := srv.URL + "/" + s.slug + "/s/test"
	n := map[int]int{}
	for i := 0; i < 100; i++ {
		st, _, _ := get(t, "GET", url, s.key, nil)
		n[st]++
	}
	if n[200] != 60 || n[429] != 40 {
		t.Errorf("statuses %v, want 60x200 and 40x429", n)
	}
}

func TestServerTimeoutsSlowHeadersAndBodyCap(t *testing.T) {
	s := newShieldEnv(t, nil)
	h := s.e.newFull(t, fullOpts{maxBody: 2 << 20}).Config.Handler
	ts := httptest.NewUnstartedServer(nil)
	ts.Config = httpx.NewServer("", h, httpx.Timeouts{ReadHeader: 200 * time.Millisecond, Read: 2 * time.Second, Write: 5 * time.Second, Idle: time.Second})
	ts.Start()
	defer ts.Close()

	// Slowloris: headers that never finish get the connection closed.
	conn, err := net.Dial("tcp", ts.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = conn.Write([]byte("GET / HTTP/1.1\r\nHost: x\r\nX-Slow: "))
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	start := time.Now()
	_, _ = io.Copy(io.Discard, bufio.NewReader(conn)) // returns when the server closes
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("slow-header connection stayed open %v", d)
	}

	// Body cap: 2 MB passes, 2 MB + 1 gets 413.
	url := ts.URL + "/" + s.slug + "/s/test"
	post := func(n int) int {
		req, _ := http.NewRequest("POST", url, strings.NewReader(strings.Repeat("a", n)))
		req.Header.Set("X-API-Key", s.key)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if st := post(2 << 20); st != 200 {
		t.Errorf("2 MB body: %d, want 200", st)
	}
	if st := post(2<<20 + 1); st != 413 {
		t.Errorf("2 MB + 1 body: %d, want 413", st)
	}
}

func TestSSEOverridesWriteTimeout(t *testing.T) {
	e := setup(t, true)
	ts := httptest.NewUnstartedServer(nil)
	ts.Config = httpx.NewServer("", e.control.Config.Handler, httpx.Timeouts{ReadHeader: time.Second, Read: time.Second, Write: 300 * time.Millisecond, Idle: time.Second})
	ts.Start()
	defer ts.Close()
	jar, _ := cookiejar.New(nil)
	c := &client{t: t, base: ts.URL, hc: &http.Client{Jar: jar}}
	slug := "e" + rnd()
	c.signup(slug)
	up := newUpstream(t)
	route := c.mkRouteWith("/e", up.URL, nil)
	key := c.mkKey(route, nil)

	resp, err := c.hc.Get(ts.URL + "/api/logs/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("stream: %d", resp.StatusCode)
	}
	rd := bufio.NewReader(resp.Body)
	if _, err := rd.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	time.Sleep(700 * time.Millisecond) // well past the 300 ms server WriteTimeout
	get(t, "GET", e.data.URL+"/"+slug+"/e/test", key, nil)
	got := make(chan string, 1)
	go func() {
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				got <- "error: " + err.Error()
				return
			}
			if strings.HasPrefix(line, "event: log") {
				got <- line
				return
			}
		}
	}()
	select {
	case l := <-got:
		if strings.HasPrefix(l, "error") {
			t.Errorf("stream broke after the write timeout: %s", l)
		}
	case <-time.After(3 * time.Second):
		t.Error("no event after the write timeout passed")
	}
}
