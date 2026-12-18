package api_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// cacheEnv creates a workspace with one cacheable route and a key.
func cacheEnv(t *testing.T, extra map[string]any) (*env, *client, *upstream, string, string, string) {
	t.Helper()
	e := setup(t, true)
	c := e.newClient(t)
	slug := "c" + rnd()
	c.signup(slug)
	up := newUpstream(t)
	ex := map[string]any{"cache_ttl_sec": 60}
	for k, v := range extra {
		ex[k] = v
	}
	route := c.mkRouteWith("/c", up.URL, ex)
	key := c.mkKey(route, nil)
	return e, c, up, route, key, "/" + slug + "/c"
}

func TestCacheHitMissAndLogging(t *testing.T) {
	e, _, up, route, key, p := cacheEnv(t, nil)
	srv := e.newFull(t, fullOpts{})
	for i, want := range []string{"MISS", "HIT", "HIT"} {
		st, h, _ := get(t, "GET", srv.URL+p+"/test", key, nil)
		if st != 200 || h.Get("X-Cache") != want {
			t.Fatalf("request %d: %d X-Cache=%q, want 200 %s", i, st, h.Get("X-Cache"), want)
		}
	}
	if n := up.count("/test"); n != 1 {
		t.Errorf("upstream hits %d, want 1", n)
	}
	e.rec.Close()
	var logged, counted int
	_ = e.pool.QueryRow(context.Background(), "SELECT count(*) FROM request_logs WHERE route_id=$1 AND cache_hit", route).Scan(&logged)
	_ = e.pool.QueryRow(context.Background(), "SELECT coalesce(sum(cache_hits),0) FROM route_stats_minute WHERE route_id=$1", route).Scan(&counted)
	if logged != 2 || counted != 2 {
		t.Errorf("cache_hit rows %d, cache_hits stat %d; want 2 and 2", logged, counted)
	}
}

func TestCacheNeverStoresPrivateOrOddResponses(t *testing.T) {
	e, _, up, _, key, p := cacheEnv(t, nil)
	srv := e.newFull(t, fullOpts{})
	cases := []struct {
		name, method, path string
		hdr                map[string]string
	}{
		{"authorization", "GET", "/test?a=auth", map[string]string{"Authorization": "Bearer x"}},
		{"cookie header", "GET", "/test?a=cookie", map[string]string{"Cookie": "s=1"}},
		{"range", "GET", "/test?a=range", map[string]string{"Range": "bytes=0-5"}},
		{"set-cookie", "GET", "/cookie", nil},
		{"private", "GET", "/private", nil},
		{"no-store", "GET", "/nostore", nil},
		{"no-cache", "GET", "/nocache", nil},
		{"pragma no-cache", "GET", "/pragma", nil},
		{"vary *", "GET", "/varystar", nil},
		{"404", "GET", "/notfound", nil},
		{"500", "GET", "/err", nil},
		{"post", "POST", "/test?a=post", nil},
		{"over 1MB", "GET", "/big", nil},
	}
	for _, tc := range cases {
		path := tc.path
		upPath := path
		if i := indexByte(path, '?'); i >= 0 {
			upPath = path[:i]
		}
		before := up.count(upPath)
		for i := 0; i < 2; i++ {
			_, h, _ := get(t, tc.method, srv.URL+p+path, key, tc.hdr)
			if h.Get("X-Cache") == "HIT" {
				t.Errorf("%s: request %d was a cache HIT", tc.name, i)
			}
		}
		if got := up.count(upPath) - before; got != 2 {
			t.Errorf("%s: upstream saw %d requests, want 2 (never cached)", tc.name, got)
		}
	}
}

func indexByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}

func TestCacheTTLExpiry(t *testing.T) {
	// Route TTL 1s.
	e, _, up, _, key, p := cacheEnv(t, map[string]any{"cache_ttl_sec": 1})
	srv := e.newFull(t, fullOpts{})
	get(t, "GET", srv.URL+p+"/test", key, nil)
	if _, h, _ := get(t, "GET", srv.URL+p+"/test", key, nil); h.Get("X-Cache") != "HIT" {
		t.Fatal("expected HIT before expiry")
	}
	time.Sleep(1300 * time.Millisecond)
	if _, h, _ := get(t, "GET", srv.URL+p+"/test", key, nil); h.Get("X-Cache") != "MISS" {
		t.Error("expected MISS after TTL expiry")
	}
	if n := up.count("/test"); n != 2 {
		t.Errorf("upstream hits %d, want 2", n)
	}
}

func TestCacheTTLIsLowerOfRouteAndMaxAge(t *testing.T) {
	// Route TTL 60s but upstream says max-age=1.
	e, _, up, _, key, p := cacheEnv(t, nil)
	srv := e.newFull(t, fullOpts{})
	get(t, "GET", srv.URL+p+"/maxage", key, nil)
	if _, h, _ := get(t, "GET", srv.URL+p+"/maxage", key, nil); h.Get("X-Cache") != "HIT" {
		t.Fatal("expected HIT")
	}
	time.Sleep(1300 * time.Millisecond)
	if _, h, _ := get(t, "GET", srv.URL+p+"/maxage", key, nil); h.Get("X-Cache") != "MISS" {
		t.Error("max-age=1 should have expired the entry")
	}
	if n := up.count("/maxage"); n != 2 {
		t.Errorf("upstream hits %d, want 2", n)
	}
}

func TestCacheInvalidatedByRouteEdit(t *testing.T) {
	e, c, up, route, key, p := cacheEnv(t, nil)
	srv := e.newFull(t, fullOpts{})
	get(t, "GET", srv.URL+p+"/test", key, nil)
	if _, h, _ := get(t, "GET", srv.URL+p+"/test", key, nil); h.Get("X-Cache") != "HIT" {
		t.Fatal("expected HIT")
	}
	if st, _, raw := c.do("PATCH", "/api/routes/"+route, map[string]any{"timeout_ms": 4000}, "same"); st != 200 {
		t.Fatalf("patch: %d %s", st, raw)
	}
	if _, h, _ := get(t, "GET", srv.URL+p+"/test", key, nil); h.Get("X-Cache") != "MISS" {
		t.Error("editing the route must invalidate its cache")
	}
	if n := up.count("/test"); n != 2 {
		t.Errorf("upstream hits %d, want 2", n)
	}
	// An edit that doesn't change cache-relevant fields (rate limit) keeps it.
	c.do("PATCH", "/api/routes/"+route, map[string]any{"rate_limit_rpm": 5000}, "same")
	if _, h, _ := get(t, "GET", srv.URL+p+"/test", key, nil); h.Get("X-Cache") != "HIT" {
		t.Error("rate limit edit should not invalidate")
	}
}

func TestCacheStampedeCollapses(t *testing.T) {
	e, _, up, _, key, p := cacheEnv(t, nil)
	srv := e.newFull(t, fullOpts{})
	var wg sync.WaitGroup
	var misses, hits atomic.Int32
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			st, h, _ := get(t, "GET", srv.URL+p+"/slowc", key, nil)
			if st != 200 {
				t.Errorf("status %d", st)
			}
			if h.Get("X-Cache") == "HIT" {
				hits.Add(1)
			} else {
				misses.Add(1)
			}
		}()
	}
	wg.Wait()
	if n := up.count("/slowc"); n != 1 {
		t.Errorf("upstream hits %d, want exactly 1", n)
	}
	if misses.Load() != 1 || hits.Load() != 49 {
		t.Errorf("misses %d hits %d, want 1 and 49", misses.Load(), hits.Load())
	}
}

func TestCacheNonCacheableFollowersMakeOwnRequest(t *testing.T) {
	e, _, up, _, key, p := cacheEnv(t, nil)
	srv := e.newFull(t, fullOpts{})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			st, h, _ := get(t, "GET", srv.URL+p+"/slowp", key, nil)
			if st != 200 || h.Get("X-Cache") == "HIT" {
				t.Errorf("status %d X-Cache %q: a private response must never be shared", st, h.Get("X-Cache"))
			}
		}()
	}
	wg.Wait()
	if n := up.count("/slowp"); n != 20 {
		t.Errorf("upstream hits %d, want 20 (every follower retries itself)", n)
	}
}

func TestCacheETag(t *testing.T) {
	e, _, up, _, key, p := cacheEnv(t, nil)
	srv := e.newFull(t, fullOpts{})
	st, h, _ := get(t, "GET", srv.URL+p+"/etag", key, nil)
	if st != 200 || h.Get("ETag") != `"v1"` || h.Get("X-Cache") != "MISS" {
		t.Fatalf("first: %d %v", st, h)
	}
	st, h, body := get(t, "GET", srv.URL+p+"/etag", key, map[string]string{"If-None-Match": `"v1"`})
	if st != 304 || h.Get("X-Cache") != "HIT" || len(body) != 0 {
		t.Errorf("matching ETag: %d X-Cache=%q body=%d", st, h.Get("X-Cache"), len(body))
	}
	st, _, body = get(t, "GET", srv.URL+p+"/etag", key, map[string]string{"If-None-Match": `"other"`})
	if st != 200 || len(body) == 0 {
		t.Errorf("non-matching ETag: %d", st)
	}
	if n := up.count("/etag"); n != 1 {
		t.Errorf("upstream hits %d, want 1", n)
	}
}

func TestCacheVaryKeepsVariantsApart(t *testing.T) {
	e, _, up, _, key, p := cacheEnv(t, nil)
	srv := e.newFull(t, fullOpts{})
	for _, v := range []string{"a", "b", "a", "b"} {
		_, _, body := get(t, "GET", srv.URL+p+"/vary", key, map[string]string{"X-Variant": v})
		if string(body) != v {
			t.Fatalf("variant %q got body %q", v, body)
		}
	}
	if n := up.count("/vary"); n != 2 {
		t.Errorf("upstream hits %d, want 2 (one per variant)", n)
	}
}

func TestCacheHitsCountTowardRateLimit(t *testing.T) {
	e, _, up, _, key, p := cacheEnv(t, map[string]any{"rate_limit_rpm": 3})
	srv := e.newFull(t, fullOpts{})
	var got []int
	for i := 0; i < 5; i++ {
		st, _, _ := get(t, "GET", srv.URL+p+"/test", key, nil)
		got = append(got, st)
	}
	want := []int{200, 200, 200, 429, 429}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("statuses %v, want %v", got, want)
		}
	}
	if n := up.count("/test"); n != 1 {
		t.Errorf("upstream hits %d, want 1", n)
	}
}

func TestCacheSkippedWhenRedisDown(t *testing.T) {
	e, _, up, _, key, p := cacheEnv(t, nil)
	rd := deadRedis()
	defer rd.Close()
	srv := e.newFull(t, fullOpts{cacheRedis: rd})
	for i := 0; i < 3; i++ {
		st, h, _ := get(t, "GET", srv.URL+p+"/test", key, nil)
		if st != 200 || h.Get("X-Cache") == "HIT" {
			t.Fatalf("request %d: %d X-Cache=%q", i, st, h.Get("X-Cache"))
		}
	}
	if n := up.count("/test"); n != 3 {
		t.Errorf("upstream hits %d, want 3", n)
	}
}
