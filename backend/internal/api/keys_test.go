package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"gatewayx/internal/database/db"
	"gatewayx/internal/keycache"
	"gatewayx/internal/logger"
	"gatewayx/internal/ratelimit"
)

func (c *client) mkKey(routeID string, rpm *int) string {
	c.t.Helper()
	body := map[string]any{"name": "test"}
	if rpm != nil {
		body["rate_limit_rpm"] = *rpm
	}
	st, m, raw := c.do("POST", "/api/routes/"+routeID+"/keys", body, "same")
	if st != 201 {
		c.t.Fatalf("create key: %d %s", st, raw)
	}
	return m["key"].(string)
}

func (c *client) mkRoute(prefix, target string, rpm int) string {
	c.t.Helper()
	st, m, raw := c.do("POST", "/api/routes", map[string]any{"path_prefix": prefix, "target_url": target, "rate_limit_rpm": rpm}, "same")
	if st != 201 {
		c.t.Fatalf("create route: %d %s", st, raw)
	}
	return m["id"].(string)
}

func hit(t *testing.T, base, path, key string) (int, http.Header) {
	t.Helper()
	req, _ := http.NewRequest("GET", base+path, nil)
	if key != "" {
		req.Header.Set("X-API-Key", key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Error(err)
		return 0, nil
	}
	resp.Body.Close()
	return resp.StatusCode, resp.Header
}

func TestKeyAuth(t *testing.T) {
	e := setup(t, true)
	c := e.newClient(t)
	slug := "k" + rnd()
	c.signup(slug)
	r1 := c.mkRoute("/one", e.upstream.URL, 1000)
	r2 := c.mkRoute("/two", e.upstream.URL, 1000)

	st, m, _ := c.do("POST", "/api/routes/"+r1+"/keys", map[string]any{"name": "k1"}, "same")
	raw := m["key"].(string)
	if st != 201 || !strings.HasPrefix(raw, "gwx_live_") || len(raw) < 40 || m["key_prefix"] != raw[:12] {
		t.Fatalf("bad key response: %d %v", st, m)
	}
	// only hash + prefix are stored; list never returns the raw key
	_, _, list := c.do("GET", "/api/routes/"+r1+"/keys", nil, "")
	if strings.Contains(string(list), raw) || strings.Contains(string(list), "key_hash") {
		t.Fatal("list leaks the key")
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM api_keys WHERE key_hash = $1 AND key_prefix = $2", keycache.Hash(raw), raw[:12]).Scan(&n); err != nil || n != 1 {
		t.Fatalf("hash not stored: %v %d", err, n)
	}
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM api_keys WHERE key_hash = $1 OR key_prefix = $1 OR name = $1", raw).Scan(&n); err != nil || n != 0 {
		t.Fatal("raw key found in database")
	}

	one, two := "/"+slug+"/one/x", "/"+slug+"/two/x"
	if st, _ := hit(t, e.data.URL, one, ""); st != 401 {
		t.Errorf("missing key: %d", st)
	}
	if st, _ := hit(t, e.data.URL, one, "gwx_live_doesnotexist"); st != 401 {
		t.Errorf("unknown key: %d", st)
	}
	if st, _ := hit(t, e.data.URL, one, raw); st != 200 {
		t.Errorf("valid key: %d", st)
	}
	if e.lastHeaders.Get("X-Api-Key") != "" {
		t.Error("X-API-Key forwarded upstream")
	}
	if st, _ := hit(t, e.data.URL, two, raw); st != 403 {
		t.Errorf("key for another route: %d", st)
	}

	// revoke: 401 immediately, even though the key was cached as valid
	id := m["id"].(string)
	if st, _, raw := c.do("DELETE", "/api/keys/"+id, nil, "same"); st != 200 {
		t.Fatalf("revoke: %d %s", st, raw)
	}
	if st, _ := hit(t, e.data.URL, one, raw); st != 401 {
		t.Errorf("revoked key: %d", st)
	}
	_ = r2
}

func TestKeyValidation(t *testing.T) {
	e := setup(t, true)
	c := e.newClient(t)
	c.signup("v" + rnd())
	r := c.mkRoute("/one", e.upstream.URL, 60)
	for _, body := range []map[string]any{{"name": ""}, {"name": "x", "rate_limit_rpm": 0}, {"name": strings.Repeat("a", 101)}} {
		if st, _, _ := c.do("POST", "/api/routes/"+r+"/keys", body, "same"); st != 400 {
			t.Errorf("%v: %d", body, st)
		}
	}
	if st, _, _ := c.do("POST", "/api/routes/"+r+"/keys", map[string]any{"name": "x"}, ""); st != 403 {
		t.Errorf("missing Origin: %d", st)
	}
}

func TestKeysTenantIsolation(t *testing.T) {
	e := setup(t, true)
	a, b := e.newClient(t), e.newClient(t)
	sa := "a" + rnd()
	a.signup(sa)
	b.signup("b" + rnd())
	route := a.mkRoute("/funds", e.upstream.URL, 100)
	st, m, _ := a.do("POST", "/api/routes/"+route+"/keys", map[string]any{"name": "mine"}, "same")
	raw, id := m["key"].(string), m["id"].(string)
	if st != 201 {
		t.Fatal("create")
	}

	if st, _, _ := b.do("POST", "/api/routes/"+route+"/keys", map[string]any{"name": "evil"}, "same"); st != 404 {
		t.Errorf("B create on A's route: %d", st)
	}
	if st, _, _ := b.do("GET", "/api/routes/"+route+"/keys", nil, ""); st != 404 {
		t.Errorf("B list A's keys: %d", st)
	}
	if st, _, _ := b.do("DELETE", "/api/keys/"+id, nil, "same"); st != 404 {
		t.Errorf("B revoke A's key: %d", st)
	}
	if st, _ := hit(t, e.data.URL, "/"+sa+"/funds/x", raw); st != 200 {
		t.Errorf("A's key damaged by B: %d", st)
	}
	anon := e.newClient(t)
	if st, _, _ := anon.do("DELETE", "/api/keys/"+id, nil, "same"); st != 401 {
		t.Errorf("anon revoke: %d", st)
	}
	var cnt int
	_ = e.pool.QueryRow(context.Background(), "SELECT count(*) FROM api_keys WHERE route_id = $1", route).Scan(&cnt)
	if cnt != 1 {
		t.Errorf("A's route has %d keys, want 1", cnt)
	}
}

func TestRateLimitConcurrent(t *testing.T) {
	e := setup(t, true)
	c := e.newClient(t)
	slug := "r" + rnd()
	c.signup(slug)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })) // race-free upstream
	defer up.Close()
	route := c.mkRoute("/lim", up.URL, 60)
	key := c.mkKey(route, nil)

	var mu sync.Mutex
	codes := map[int]int{}
	var retry string
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			st, h := hit(t, e.data.URL, "/"+slug+"/lim/x", key)
			mu.Lock()
			codes[st]++
			if st == 429 {
				retry = h.Get("Retry-After")
				if h.Get("X-RateLimit-Limit") != "60" || h.Get("X-RateLimit-Remaining") != "0" {
					t.Errorf("429 headers: %v", h)
				}
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	if codes[200] != 60 || codes[429] != 40 {
		t.Fatalf("got %v, want 60x200 and 40x429", codes)
	}
	if retry == "" || retry == "0" {
		t.Errorf("Retry-After = %q", retry)
	}

	// per-key override beats the route default
	two := 2
	k2 := c.mkKey(route, &two)
	for i, want := range []int{200, 200, 429} {
		if st, _ := hit(t, e.data.URL, "/"+slug+"/lim/x", k2); st != want {
			t.Errorf("override request %d: %d want %d", i, st, want)
		}
	}
}

// deadRedis points at a closed port, like a stopped Redis container.
func deadRedis() *redis.Client {
	return redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 50 * time.Millisecond, MaxRetries: -1})
}

func TestRedisDown(t *testing.T) {
	e := setup(t, true)
	c := e.newClient(t)
	slug := "d" + rnd()
	c.signup(slug)
	route := c.mkRoute("/dn", e.upstream.URL, 5)
	key := c.mkKey(route, nil)
	revoked := c.mkKey(route, nil)
	var id string
	_ = e.pool.QueryRow(context.Background(), "SELECT id::text FROM api_keys WHERE key_hash = $1", keycache.Hash(revoked)).Scan(&id)
	c.do("DELETE", "/api/keys/"+id, nil, "same")

	q := db.New(e.pool)
	rd := deadRedis()
	defer rd.Close()
	srv := e.newData(keycache.New(rd, q, 50*time.Millisecond), ratelimit.New(rd, 50*time.Millisecond))
	defer srv.Close()
	path := "/" + slug + "/dn/x"

	if st, _ := hit(t, srv.URL, path, "gwx_live_nope"); st != 401 {
		t.Errorf("invalid key, Redis down: %d", st)
	}
	if st, _ := hit(t, srv.URL, path, ""); st != 401 {
		t.Errorf("missing key, Redis down: %d", st)
	}
	if st, _ := hit(t, srv.URL, path, revoked); st != 401 {
		t.Errorf("revoked key, Redis down: %d", st)
	}
	// valid key is served and limited (5/min) by the in-memory fallback
	var ok, limited int
	for i := 0; i < 8; i++ {
		switch st, _ := hit(t, srv.URL, path, key); st {
		case 200:
			ok++
		case 429:
			limited++
		default:
			t.Fatalf("valid key, Redis down: %d", st)
		}
	}
	if ok != 5 || limited != 3 {
		t.Errorf("fallback limiter: %d allowed, %d limited; want 5 and 3", ok, limited)
	}

	// Redis and PostgreSQL both down for key lookups: fail closed.
	bad, err := pgxpool.New(context.Background(), "postgres://x:y@127.0.0.1:1/z?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Close()
	srv2 := e.newData(keycache.New(rd, db.New(bad), 50*time.Millisecond), ratelimit.New(rd, 50*time.Millisecond))
	defer srv2.Close()
	if st, _ := hit(t, srv2.URL, path, key); st != 503 {
		t.Errorf("both down: %d, want 503", st)
	}
}

func TestLoggingAndStats(t *testing.T) {
	e := setup(t, true)
	c := e.newClient(t)
	slug := "l" + rnd()
	c.signup(slug)
	route := c.mkRoute("/lg", e.upstream.URL, 1000)
	key := c.mkKey(route, nil)

	base := "/" + slug + "/lg/x"
	hit(t, e.data.URL, base+"?token=supersecret", key)
	hit(t, e.data.URL, base, key)
	hit(t, e.data.URL, base, "")                       // 401, route known
	hit(t, e.data.URL, "/"+slug+"/nothing?q=zzz", key) // 404, unmatched
	e.rec.Close()                                      // drain the writer and flush counters

	ctx := context.Background()
	var n int
	count := func(q string, args ...any) int {
		if err := e.pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if got := count("SELECT count(*) FROM request_logs WHERE route_id = $1 AND status_code = 200 AND api_key_id IS NOT NULL AND user_id IS NOT NULL", route); got != 2 {
		t.Errorf("200 rows: %d", got)
	}
	if got := count("SELECT count(*) FROM request_logs WHERE route_id = $1 AND status_code = 401 AND api_key_id IS NULL", route); got != 1 {
		t.Errorf("401 rows: %d", got)
	}
	if got := count("SELECT count(*) FROM request_logs WHERE path = $1 AND status_code = 404 AND route_id IS NULL AND user_id IS NULL", "/"+slug+"/nothing"); got != 1 {
		t.Errorf("404 row (unmatched, NULL ids, no query): %d", got)
	}
	if got := count("SELECT count(*) FROM request_logs WHERE path LIKE '%supersecret%' OR path LIKE '%zzz%' OR path LIKE '%?%'"); got != 0 {
		t.Errorf("query string logged: %d", got)
	}
	if got := count("SELECT coalesce(sum(requests),0) FROM route_stats_minute WHERE route_id = $1", route); got != 3 {
		t.Errorf("stats requests: %d, want 3 (404 has no route)", got)
	}
	if got := count("SELECT count(*) FROM api_keys WHERE route_id = $1 AND last_used_at IS NOT NULL", route); got != 1 {
		t.Errorf("last_used_at not set: %d", got)
	}
}

func TestStatsFlushAdds(t *testing.T) {
	e := setup(t, true)
	c := e.newClient(t)
	c.signup("s" + rnd())
	route := c.mkRoute("/st", e.upstream.URL, 60)
	rec := logger.New(logger.PGStore{Q: db.New(e.pool)}, e.log, logger.Options{StatsEvery: time.Hour})
	at := time.Now().Truncate(time.Minute).Add(10 * time.Second)
	ctx := context.Background()

	rec.Count(route, 200, 3, false, at)    // bucket 0 (<=5)
	rec.Count(route, 200, 30, false, at)   // bucket 3 (<=50)
	rec.Count(route, 200, 9999, false, at) // overflow
	rec.Count(route, 500, 7, false, at)
	rec.Flush(ctx)
	rec.Count(route, 200, 4, false, at) // second flush must add, not replace
	rec.Flush(ctx)

	type row struct {
		reqs int64
		b    []int64
	}
	get := func(status int) row {
		var r row
		err := e.pool.QueryRow(ctx, "SELECT requests, latency_buckets FROM route_stats_minute WHERE route_id=$1 AND bucket_start=$2 AND status_code=$3", route, at.Truncate(time.Minute), status).Scan(&r.reqs, &r.b)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r200, r500 := get(200), get(500)
	if r200.reqs != 4 || len(r200.b) != logger.NumBuckets || r200.b[0] != 2 || r200.b[3] != 1 || r200.b[logger.NumBuckets-1] != 1 {
		t.Errorf("200 row: %+v", r200)
	}
	if r500.reqs != 1 || r500.b[1] != 1 {
		t.Errorf("500 row: %+v", r500)
	}
}
