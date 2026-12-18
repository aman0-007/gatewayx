package api_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"gatewayx/internal/cache"
	"gatewayx/internal/database/db"
	"gatewayx/internal/keycache"
	"gatewayx/internal/middleware"
	"gatewayx/internal/proxy"
	"gatewayx/internal/ratelimit"
	"gatewayx/internal/shield"
)

// upstream is a stand-in for mock-upstream that counts hits per path.
type upstream struct {
	*httptest.Server
	mu   sync.Mutex
	hits map[string]int
}

func newUpstream(t *testing.T) *upstream {
	u := &upstream{hits: map[string]int{}}
	u.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.hits[r.URL.Path]++
		n := u.hits[r.URL.Path]
		u.mu.Unlock()
		h := w.Header()
		h.Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/private":
			h.Set("Cache-Control", "private, max-age=60")
		case "/nostore":
			h.Set("Cache-Control", "no-store")
		case "/nocache":
			h.Set("Cache-Control", "max-age=60, no-cache")
		case "/pragma":
			h.Set("Pragma", "no-cache")
		case "/cookie":
			http.SetCookie(w, &http.Cookie{Name: "s", Value: "v"})
		case "/varystar":
			h.Set("Vary", "*")
		case "/notfound":
			w.WriteHeader(404)
		case "/err":
			w.WriteHeader(500)
		case "/big":
			h.Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte(strings.Repeat("x", 2<<20)))
			return
		case "/etag":
			h.Set("ETag", `"v1"`)
		case "/maxage":
			h.Set("Cache-Control", "max-age=1")
		case "/vary":
			h.Set("Vary", "X-Variant")
			_, _ = w.Write([]byte(r.Header.Get("X-Variant")))
			return
		case "/slowc":
			time.Sleep(250 * time.Millisecond)
		case "/slowp":
			h.Set("Cache-Control", "private")
			time.Sleep(250 * time.Millisecond)
		case "/slow":
			h.Set("Cache-Control", "no-store")
			time.Sleep(300 * time.Millisecond)
		}
		_, _ = w.Write([]byte(`{"n":` + itoa(n) + `}`))
	}))
	t.Cleanup(u.Close)
	return u
}

func itoa(n int) string { return strconv.Itoa(n) }

func (u *upstream) count(path string) int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.hits[path]
}

type fullOpts struct {
	cacheRedis *redis.Client // nil uses the real test Redis
	noCache    bool
	sh         *shield.Shield
	keys       proxy.KeySource
	lim        proxy.Limiter
	cacheMax   int64
	maxBody    int64
}

// newFull builds a data plane with cache, bulkhead/breaker and (optionally) the shield,
// in the same order as production.
func (e *env) newFull(t *testing.T, o fullOpts) *httptest.Server {
	if o.keys == nil {
		o.keys = keycache.New(e.rdb, db.New(e.pool), 50*time.Millisecond)
	}
	if o.lim == nil {
		o.lim = ratelimit.New(e.rdb, 50*time.Millisecond)
	}
	if o.maxBody == 0 {
		o.maxBody = 1024
	}
	if o.cacheMax == 0 {
		o.cacheMax = 1 << 20
	}
	crd := o.cacheRedis
	if crd == nil {
		crd = e.rdb
	}
	po := proxy.Options{
		Routes: e.routes, Keys: o.keys, Limiter: o.lim, Box: e.box, AllowCIDRs: prefixes(e.allow),
		MaxBodyBytes: o.maxBody, Log: e.log, Guards: e.guards, Shield: o.sh,
	}
	if !o.noCache {
		po.Cache = cache.New(crd, 50*time.Millisecond, o.cacheMax)
	}
	var h http.Handler = proxy.New(po)
	if o.sh != nil {
		h = o.sh.Middleware(h)
	}
	srv := httptest.NewServer(middleware.RequestID(e.rec.Middleware(middleware.Recover(e.log)(h))))
	t.Cleanup(srv.Close)
	return srv
}

func (c *client) mkRouteWith(prefix, target string, extra map[string]any) string {
	c.t.Helper()
	body := map[string]any{"path_prefix": prefix, "target_url": target, "rate_limit_rpm": 100000}
	for k, v := range extra {
		body[k] = v
	}
	st, m, raw := c.do("POST", "/api/routes", body, "same")
	if st != 201 {
		c.t.Fatalf("create route: %d %s", st, raw)
	}
	return m["id"].(string)
}

// get sends a request with an API key and optional extra headers.
func get(t *testing.T, method, url, key string, hdr map[string]string) (int, http.Header, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, url, nil)
	if key != "" {
		req.Header.Set("X-API-Key", key)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Error(err)
		return 0, nil, nil
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, b
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }
