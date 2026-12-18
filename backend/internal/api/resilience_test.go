package api_test

import (
	"net"
	"sync"
	"testing"
	"time"
)

func breakerState(c *client, route string) string {
	c.t.Helper()
	st, _, raw := c.do("GET", "/api/routes", nil, "")
	if st != 200 {
		c.t.Fatalf("list routes: %d", st)
	}
	var out []struct {
		ID           string `json:"id"`
		BreakerState string `json:"breaker_state"`
	}
	if err := jsonUnmarshal(raw, &out); err != nil {
		c.t.Fatal(err)
	}
	for _, r := range out {
		if r.ID == route {
			return r.BreakerState
		}
	}
	c.t.Fatalf("route %s not listed", route)
	return ""
}

func TestBulkheadIsolatesRoutes(t *testing.T) {
	e := setup(t, true)
	c := e.newClient(t)
	slug := "b" + rnd()
	c.signup(slug)
	up := newUpstream(t)
	small := c.mkRouteWith("/small", up.URL, map[string]any{"max_concurrent": 2})
	other := c.mkRouteWith("/other", up.URL, nil)
	k1, k2 := c.mkKey(small, nil), c.mkKey(other, nil)
	srv := e.newFull(t, fullOpts{})

	var wg sync.WaitGroup
	var mu sync.Mutex
	codes := map[int]int{}
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			st, h, _ := get(t, "GET", srv.URL+"/"+slug+"/small/slow", k1, nil)
			if st == 503 && h.Get("Content-Type") != "application/json" {
				t.Errorf("503 is not JSON: %q", h.Get("Content-Type"))
			}
			mu.Lock()
			codes[st]++
			mu.Unlock()
		}()
	}
	time.Sleep(100 * time.Millisecond) // the flood is in flight
	start := time.Now()
	st, _, _ := get(t, "GET", srv.URL+"/"+slug+"/other/test", k2, nil)
	if d := time.Since(start); st != 200 || d > 150*time.Millisecond {
		t.Errorf("other route: %d in %v, want 200 at normal latency", st, d)
	}
	wg.Wait()
	if codes[200] != 2 || codes[503] != 8 {
		t.Errorf("small route statuses %v, want 2x200 and 8x503", codes)
	}
	if n := up.count("/slow"); n != 2 {
		t.Errorf("upstream saw %d slow requests, want 2 (rejected requests never reach it)", n)
	}
}

func TestCacheHitsAndRejectionsTakeNoBulkheadSlot(t *testing.T) {
	e := setup(t, true)
	c := e.newClient(t)
	slug := "h" + rnd()
	c.signup(slug)
	up := newUpstream(t)
	route := c.mkRouteWith("/one", up.URL, map[string]any{"max_concurrent": 1, "cache_ttl_sec": 60})
	key := c.mkKey(route, nil)
	srv := e.newFull(t, fullOpts{})
	base := srv.URL + "/" + slug + "/one"
	get(t, "GET", base+"/test", key, nil) // warm the cache

	done := make(chan struct{})
	go func() { get(t, "GET", base+"/slow", key, nil); close(done) }() // takes the only slot
	time.Sleep(80 * time.Millisecond)
	if st, h, _ := get(t, "GET", base+"/test", key, nil); st != 200 || h.Get("X-Cache") != "HIT" {
		t.Errorf("cache hit while the slot is busy: %d %q", st, h.Get("X-Cache"))
	}
	if st, _, _ := get(t, "GET", base+"/test", "gwx_live_bad", nil); st != 401 {
		t.Errorf("unauthenticated: %d, want 401 (not 503)", st)
	}
	if st, _, _ := get(t, "GET", base+"/other", key, nil); st != 503 {
		t.Errorf("uncached request with the slot busy: %d, want 503", st)
	}
	<-done
	if n := up.count("/other"); n != 0 {
		t.Errorf("rejected request reached the upstream %d times", n)
	}
}

func TestBreakerOpensHalfOpensAndCloses(t *testing.T) {
	e := setup(t, true)
	c := e.newClient(t)
	slug := "k" + rnd()
	c.signup(slug)
	up := newUpstream(t)
	bad := c.mkRouteWith("/bad", up.URL, nil)
	good := c.mkRouteWith("/good", up.URL, nil)
	kb, kg := c.mkKey(bad, nil), c.mkKey(good, nil)
	srv := e.newFull(t, fullOpts{noCache: true})
	badBase, goodBase := srv.URL+"/"+slug+"/bad", srv.URL+"/"+slug+"/good"

	for i := 0; i < 5; i++ {
		if st, _, _ := get(t, "GET", badBase+"/err", kb, nil); st != 500 {
			t.Fatalf("request %d: %d, want upstream 500", i, st)
		}
	}
	if s := breakerState(c, bad); s != "open" {
		t.Fatalf("state %q, want open", s)
	}
	start := time.Now()
	st, h, _ := get(t, "GET", badBase+"/test", kb, nil)
	if st != 503 || h.Get("Content-Type") != "application/json" || time.Since(start) > 100*time.Millisecond {
		t.Errorf("open circuit: %d in %v", st, time.Since(start))
	}
	if n := up.count("/test"); n != 0 {
		t.Errorf("open circuit let a request through (%d)", n)
	}
	// Other routes are unaffected.
	if st, _, _ := get(t, "GET", goodBase+"/test", kg, nil); st != 200 {
		t.Errorf("other route: %d", st)
	}
	if s := breakerState(c, good); s != "closed" {
		t.Errorf("other route state %q", s)
	}

	time.Sleep(500 * time.Millisecond) // OpenFor is 400ms in tests
	if s := breakerState(c, bad); s != "half-open" {
		t.Fatalf("state %q, want half-open", s)
	}
	for i := 0; i < 3; i++ { // 3 successful probes close it
		if st, _, _ := get(t, "GET", badBase+"/test", kb, nil); st != 200 {
			t.Fatalf("probe %d: %d", i, st)
		}
	}
	if s := breakerState(c, bad); s != "closed" {
		t.Errorf("state %q after successful probes, want closed", s)
	}
}

func TestBreakerFailedProbeReopens(t *testing.T) {
	e := setup(t, true)
	c := e.newClient(t)
	slug := "r" + rnd()
	c.signup(slug)
	up := newUpstream(t)
	route := c.mkRouteWith("/r", up.URL, nil)
	key := c.mkKey(route, nil)
	srv := e.newFull(t, fullOpts{noCache: true})
	base := srv.URL + "/" + slug + "/r"
	for i := 0; i < 5; i++ {
		get(t, "GET", base+"/err", key, nil)
	}
	time.Sleep(500 * time.Millisecond)
	get(t, "GET", base+"/err", key, nil) // failed probe
	if s := breakerState(c, route); s != "open" {
		t.Errorf("state %q after a failed probe, want open", s)
	}
}

func TestBreaker4xxDoesNotTrip(t *testing.T) {
	e := setup(t, true)
	c := e.newClient(t)
	slug := "f" + rnd()
	c.signup(slug)
	up := newUpstream(t)
	route := c.mkRouteWith("/f", up.URL, nil)
	key := c.mkKey(route, nil)
	srv := e.newFull(t, fullOpts{noCache: true})
	for i := 0; i < 20; i++ {
		if st, _, _ := get(t, "GET", srv.URL+"/"+slug+"/f/notfound", key, nil); st != 404 {
			t.Fatalf("got %d", st)
		}
	}
	if s := breakerState(c, route); s != "closed" {
		t.Errorf("state %q after 20x404, want closed", s)
	}
}

func TestBreakerConnectionRefusedTrips(t *testing.T) {
	if conn, err := net.DialTimeout("tcp", "172.28.0.10:9000", time.Second); err != nil {
		t.Skip("mock-upstream at 172.28.0.10 is not reachable")
	} else {
		conn.Close()
	}
	e := setup(t, true)
	c := e.newClient(t)
	slug := "x" + rnd()
	c.signup(slug)
	up := newUpstream(t)
	dead := c.mkRouteWith("/dead", "http://172.28.0.10:9001", nil) // nothing listens on 9001
	live := c.mkRouteWith("/live", up.URL, nil)
	kd, kl := c.mkKey(dead, nil), c.mkKey(live, nil)
	srv := e.newFull(t, fullOpts{noCache: true})
	for i := 0; i < 5; i++ {
		if st, _, _ := get(t, "GET", srv.URL+"/"+slug+"/dead/x", kd, nil); st != 502 {
			t.Fatalf("request %d: %d, want 502", i, st)
		}
	}
	if s := breakerState(c, dead); s != "open" {
		t.Fatalf("state %q, want open", s)
	}
	if st, _, _ := get(t, "GET", srv.URL+"/"+slug+"/dead/x", kd, nil); st != 503 {
		t.Errorf("open: %d, want 503", st)
	}
	if st, _, _ := get(t, "GET", srv.URL+"/"+slug+"/live/test", kl, nil); st != 200 {
		t.Errorf("live route: %d", st)
	}
}

func TestBreakerTimeoutsCount(t *testing.T) {
	e := setup(t, true)
	c := e.newClient(t)
	slug := "t" + rnd()
	c.signup(slug)
	up := newUpstream(t)
	route := c.mkRouteWith("/t", up.URL, map[string]any{"timeout_ms": 50})
	key := c.mkKey(route, nil)
	srv := e.newFull(t, fullOpts{noCache: true})
	for i := 0; i < 5; i++ {
		if st, _, _ := get(t, "GET", srv.URL+"/"+slug+"/t/slow", key, nil); st != 504 {
			t.Fatalf("request %d: %d, want 504", i, st)
		}
	}
	if s := breakerState(c, route); s != "open" {
		t.Errorf("state %q after 5 timeouts, want open", s)
	}
}
