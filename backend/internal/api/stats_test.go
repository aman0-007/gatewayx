package api_test

import (
	"bufio"
	"context"
	"net/http"
	"runtime"
	"strings"
	"testing"
	"time"

	"gatewayx/internal/logstream"
)

// tenant is a signed-in user with one route and one API key.
type tenant struct {
	c       *client
	slug    string
	routeID string
	key     string
}

func (e *env) newTenant(t *testing.T, prefix string, rpm int) tenant {
	t.Helper()
	c := e.newClient(t)
	slug := prefix + rnd()
	c.signup(slug)
	st, r, raw := c.do("POST", "/api/routes", map[string]any{"path_prefix": "/funds", "target_url": e.upstream.URL, "rate_limit_rpm": rpm}, "same")
	if st != 201 {
		t.Fatalf("create route: %d %s", st, raw)
	}
	id := r["id"].(string)
	return tenant{c: c, slug: slug, routeID: id, key: c.mkKey(id, nil)}
}

func (e *env) hit(t *testing.T, slug, path, key string) int {
	t.Helper()
	req, _ := http.NewRequest("GET", e.data.URL+"/"+slug+path, nil)
	if key != "" {
		req.Header.Set("X-API-Key", key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func (e *env) flushStats() { e.rec.Flush(context.Background()) }

func waitFor(t *testing.T, what string, f func() bool) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if f() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func num(m map[string]any, k string) float64 { v, _ := m[k].(float64); return v }

func TestStatsTenantIsolation(t *testing.T) {
	e := setup(t, true)
	a, b := e.newTenant(t, "sa", 2), e.newTenant(t, "sb", 100)

	// A: 2 OK, 1 x 429, 1 x 401, 1 unmatched 404
	for i, want := range []int{200, 200, 429} {
		if got := e.hit(t, a.slug, "/funds/x", a.key); got != want {
			t.Fatalf("A request %d: got %d want %d", i, got, want)
		}
	}
	if got := e.hit(t, a.slug, "/funds/x", ""); got != 401 {
		t.Fatalf("A no key: %d", got)
	}
	e.hit(t, a.slug, "/other", "")
	e.flushStats()

	waitFor(t, "A's logs", func() bool {
		_, m, _ := a.c.do("GET", "/api/logs/recent?limit=50", nil, "")
		l, _ := m["logs"].([]any)
		return len(l) >= 4
	})

	st, ov, raw := a.c.do("GET", "/api/stats/overview?range=1h", nil, "")
	if st != 200 || num(ov, "total_requests") != 4 || num(ov, "limited_429") != 1 || num(ov, "active_routes") != 1 || num(ov, "active_keys") != 1 {
		t.Fatalf("A overview: %d %s", st, raw)
	}
	if st, tr, raw := a.c.do("GET", "/api/stats/traffic?range=1h&route_id="+a.routeID, nil, ""); st != 200 || len(tr["points"].([]any)) == 0 {
		t.Fatalf("A traffic: %d %s", st, raw)
	}
	if st, lat, _ := a.c.do("GET", "/api/stats/latency?range=24h", nil, ""); st != 200 || len(lat["routes"].([]any)) != 1 || lat["estimated"] != true {
		t.Fatalf("A latency: %d %v", st, lat)
	}
	if st, ips, raw := a.c.do("GET", "/api/stats/top-limited-ips?range=7d", nil, ""); st != 200 || len(ips["ips"].([]any)) != 1 {
		t.Fatalf("A top ips: %d %s", st, raw)
	}
	_, logs, raw := a.c.do("GET", "/api/logs/recent", nil, "")
	if strings.Contains(string(raw), "?") || strings.Contains(string(raw), a.key) {
		t.Fatalf("log payload leaks query string or key: %s", raw)
	}
	_ = logs

	// B sees nothing of A.
	if st, m, raw := b.c.do("GET", "/api/stats/overview", nil, ""); st != 200 || num(m, "total_requests") != 0 || num(m, "limited_429") != 0 {
		t.Fatalf("B overview: %d %s", st, raw)
	}
	if _, m, raw := b.c.do("GET", "/api/stats/traffic?range=7d", nil, ""); len(m["points"].([]any)) != 0 {
		t.Fatalf("B traffic: %s", raw)
	}
	if _, m, raw := b.c.do("GET", "/api/stats/latency?range=7d", nil, ""); len(m["routes"].([]any)) != 0 {
		t.Fatalf("B latency: %s", raw)
	}
	if _, m, raw := b.c.do("GET", "/api/stats/top-limited-ips?range=7d", nil, ""); len(m["ips"].([]any)) != 0 {
		t.Fatalf("B ips: %s", raw)
	}
	if _, m, raw := b.c.do("GET", "/api/logs/recent", nil, ""); len(m["logs"].([]any)) != 0 {
		t.Fatalf("B logs: %s", raw)
	}
	// A's route id as B, and junk ids -> 404
	for _, id := range []string{a.routeID, "00000000-0000-0000-0000-000000000000", "junk"} {
		if st, _, _ := b.c.do("GET", "/api/stats/traffic?route_id="+id, nil, ""); st != 404 {
			t.Fatalf("B traffic with route_id %s: %d", id, st)
		}
	}
	// validation and auth
	if st, _, _ := a.c.do("GET", "/api/stats/overview?range=99d", nil, ""); st != 400 {
		t.Fatalf("bad range: %d", st)
	}
	if st, _, _ := a.c.do("GET", "/api/logs/recent?limit=0", nil, ""); st != 400 {
		t.Fatalf("bad limit: %d", st)
	}
	anon := e.newClient(t)
	for _, p := range []string{"/api/stats/overview", "/api/stats/traffic", "/api/stats/latency", "/api/stats/top-limited-ips", "/api/logs/recent", "/api/logs/stream"} {
		if st, _, _ := anon.do("GET", p, nil, ""); st != 401 {
			t.Fatalf("anon %s: %d", p, st)
		}
	}
}

// openStream opens the SSE stream and returns a channel of data lines.
func openStream(t *testing.T, c *client) (context.CancelFunc, <-chan string, int) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel) // never leave a stream open: httptest Close would block
	req, _ := http.NewRequestWithContext(ctx, "GET", c.base+"/api/logs/stream", nil)
	for _, ck := range c.hc.Jar.Cookies(req.URL) {
		req.AddCookie(ck)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		cancel()
		return func() {}, nil, resp.StatusCode
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	out := make(chan string, 64)
	go func() {
		defer resp.Body.Close()
		defer close(out)
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "data: ") {
				out <- strings.TrimPrefix(sc.Text(), "data: ")
			}
		}
	}()
	return cancel, out, 200
}

func TestLogStream(t *testing.T) {
	e := setup(t, true)
	a, b := e.newTenant(t, "la", 100), e.newTenant(t, "lb", 100)
	base := runtime.NumGoroutine()

	cancelA, evA, st := openStream(t, a.c)
	if st != 200 {
		t.Fatalf("A stream: %d", st)
	}
	cancelB, evB, st := openStream(t, b.c)
	if st != 200 {
		t.Fatalf("B stream: %d", st)
	}
	waitFor(t, "2 subscribers", func() bool { return e.hub.Count() == 2 })

	e.hit(t, "nobody"+rnd(), "/funds/x", "") // unmatched route: never delivered
	start := time.Now()
	if got := e.hit(t, a.slug, "/funds/ping?secret=1", a.key); got != 200 {
		t.Fatalf("hit: %d", got)
	}
	select {
	case line := <-evA:
		if time.Since(start) > 2*time.Second {
			t.Fatal("event took more than 2s")
		}
		if !strings.Contains(line, `/funds/ping"`) || !strings.Contains(line, `"path_prefix":"/funds"`) || !strings.Contains(line, `"status":200`) ||
			strings.Contains(line, "secret=1") || strings.Contains(line, a.key) {
			t.Fatalf("bad event: %s", line)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("A did not receive its event within 2s")
	}
	select {
	case line := <-evB:
		t.Fatalf("B received another tenant's/unmatched event: %s", line)
	case <-time.After(700 * time.Millisecond):
	}

	// per-user limit: A holds 1, may open 4 more, the 6th is refused
	var cancels []context.CancelFunc
	for i := 0; i < 4; i++ {
		c, _, st := openStream(t, a.c)
		if st != 200 {
			t.Fatalf("extra stream %d: %d", i, st)
		}
		cancels = append(cancels, c)
	}
	if _, _, st := openStream(t, a.c); st != 429 {
		t.Fatalf("6th stream: %d", st)
	}
	for _, c := range cancels {
		c()
	}

	// disconnect cleans up
	cancelA()
	cancelB()
	waitFor(t, "subscriptions removed", func() bool { return e.hub.Count() == 0 })
	waitFor(t, "goroutines to settle", func() bool {
		// keep-alive connections are not leaks; drop them before counting
		http.DefaultClient.CloseIdleConnections()
		a.c.hc.CloseIdleConnections()
		b.c.hc.CloseIdleConnections()
		return runtime.NumGoroutine() <= base+2
	})
}

func TestSlowSubscriberDoesNotBlock(t *testing.T) {
	e := setup(t, true)
	a := e.newTenant(t, "sl", 100000)
	uid := userIDOf(t, a)
	sub, ok := e.hub.Subscribe(uid)
	if !ok {
		t.Fatal("subscribe")
	}
	defer e.hub.Unsubscribe(sub) // never read: its buffer fills and then drops

	start := time.Now()
	for i := 0; i < 100000; i++ {
		e.hub.Publish(uid, logstream.Event{Status: 200})
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("publishing to a full subscriber took %v", d)
	}
	if len(sub.C) != logstream.SubBuffer {
		t.Fatalf("buffer %d", len(sub.C))
	}
	start = time.Now()
	for i := 0; i < 50; i++ {
		if got := e.hit(t, a.slug, "/funds/x", a.key); got != 200 {
			t.Fatalf("proxy: %d", got)
		}
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("proxy slowed down by a slow subscriber: %v", d)
	}
}

func userIDOf(t *testing.T, a tenant) string {
	t.Helper()
	_, m, _ := a.c.do("GET", "/api/auth/me", nil, "")
	id, _ := m["id"].(string)
	if id == "" {
		id, _ = m["user_id"].(string)
	}
	if id == "" {
		t.Fatalf("no user id in /me: %v", m)
	}
	return id
}
