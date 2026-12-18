package api_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"gatewayx/internal/api"
	"gatewayx/internal/database/db"
	"gatewayx/internal/keycache"
	"gatewayx/internal/logger"
	"gatewayx/internal/logstream"
	"gatewayx/internal/middleware"
	"gatewayx/internal/proxy"
	"gatewayx/internal/ratelimit"
	"gatewayx/internal/resilience"
	"gatewayx/internal/routecache"
	"gatewayx/internal/secrets"
)

// Integration tests need real Postgres and Redis (a throwaway test database):
//
//	TEST_DATABASE_URL=postgres://...@localhost:5433/gatewayx_test?sslmode=disable
//	TEST_REDIS_URL=redis://localhost:6379/15
type env struct {
	control, data *httptest.Server
	upstream      *httptest.Server
	rdb           *redis.Client
	pool          *pgxpool.Pool
	rec           *logger.Recorder
	hub           *logstream.Hub
	box           *secrets.Box
	routes        *routecache.Cache
	log           *slog.Logger
	allow         []string
	guards        *resilience.Registry
	lastHeaders   http.Header
	lastPath      string
}

func setup(t *testing.T, allowUpstream bool) *env {
	t.Helper()
	dbURL, redisURL := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_REDIS_URL")
	if dbURL == "" || redisURL == "" {
		t.Skip("TEST_DATABASE_URL / TEST_REDIS_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ro, _ := redis.ParseURL(redisURL)
	rdb := redis.NewClient(ro)
	t.Cleanup(func() { rdb.Close() })

	e := &env{rdb: rdb, pool: pool}
	e.upstream = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.lastHeaders, e.lastPath = r.Header.Clone(), r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":"hello from upstream"}`))
	}))
	t.Cleanup(e.upstream.Close)

	key := make([]byte, 32)
	_, _ = rand.Read(key)
	box, _ := secrets.New(key)
	q := db.New(pool)
	routes := routecache.New(rdb, q, time.Second)
	keys := keycache.New(rdb, q, 50*time.Millisecond)
	e.hub = logstream.New()
	e.rec = logger.New(logger.PGStore{Q: q}, slog.New(slog.NewTextHandler(io.Discard, nil)), logger.Options{StatsEvery: time.Hour, Hub: e.hub})
	e.rec.Start()
	t.Cleanup(e.rec.Close)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	var allow []string
	if allowUpstream {
		allow = []string{"127.0.0.1/32", "172.28.0.10/32"}
	}
	e.guards = resilience.New(resilience.Config{MinRequests: 5, FailureRatio: 0.5, OpenFor: 400 * time.Millisecond, HalfOpenMax: 3, Window: time.Minute})
	e.control = httptest.NewServer(api.New(api.Deps{
		Breakers: e.guards,
		Pool:     pool, Redis: rdb, Box: box, Routes: routes, Keys: keys, Log: log, DepTimeout: time.Second,
		SessionTTL: time.Hour, AllowedOrigins: []string{"http://localhost:5173"}, OpenAPI: []byte("openapi: 3.0.3"),
		AllowCIDRs: allow, Hub: e.hub,
	}))
	t.Cleanup(e.control.Close)
	e.box, e.routes, e.log, e.allow = box, routes, log, allow
	e.data = e.newData(keys, ratelimit.New(rdb, 50*time.Millisecond))
	return e
}

// newData builds a data plane server with the given key source and limiter.
func (e *env) newData(keys proxy.KeySource, lim proxy.Limiter) *httptest.Server {
	srv := httptest.NewServer(middleware.RequestID(e.rec.Middleware(proxy.New(proxy.Options{
		Routes: e.routes, Keys: keys, Limiter: lim,
		Box: e.box, AllowCIDRs: prefixes(e.allow), MaxBodyBytes: 1024, Log: e.log,
	}))))
	return srv
}

type client struct {
	t    *testing.T
	base string
	hc   *http.Client
}

func (e *env) newClient(t *testing.T) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: e.control.URL, hc: &http.Client{Jar: jar}}
}

func (c *client) do(method, path string, body any, origin string) (int, map[string]any, []byte) {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	if origin == "same" {
		origin = c.base
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return resp.StatusCode, m, raw
}

func rnd() string { b := make([]byte, 5); _, _ = rand.Read(b); return hex.EncodeToString(b) }

func (c *client) signup(slug string) string {
	email := slug + "@example.com"
	st, _, raw := c.do("POST", "/api/auth/signup", map[string]string{"email": email, "password": "correct-horse-battery", "workspace_slug": slug}, "same")
	if st != 201 {
		c.t.Fatalf("signup %d %s", st, raw)
	}
	return email
}

func TestAuthFlow(t *testing.T) {
	e := setup(t, false)
	c := e.newClient(t)
	slug := "u" + rnd()

	// unauthenticated
	if st, _, _ := c.do("GET", "/api/auth/me", nil, ""); st != 401 {
		t.Fatalf("me without session: %d", st)
	}
	// CSRF: missing / foreign Origin refused, allowed Origin accepted
	body := map[string]string{"email": slug + "@example.com", "password": "correct-horse-battery", "workspace_slug": slug}
	if st, _, _ := c.do("POST", "/api/auth/signup", body, ""); st != 403 {
		t.Fatalf("signup without Origin: %d", st)
	}
	if st, _, _ := c.do("POST", "/api/auth/signup", body, "https://evil.example"); st != 403 {
		t.Fatalf("signup with foreign Origin: %d", st)
	}
	// validation
	for _, bad := range []map[string]string{
		{"email": "nope", "password": "correct-horse-battery", "workspace_slug": slug},
		{"email": slug + "@example.com", "password": "short", "workspace_slug": slug},
		{"email": slug + "@example.com", "password": "correct-horse-battery", "workspace_slug": "Bad_Slug"},
		{"email": slug + "@example.com", "password": "correct-horse-battery", "workspace_slug": "-ab"},
	} {
		if st, _, _ := c.do("POST", "/api/auth/signup", bad, "same"); st != 400 {
			t.Fatalf("bad signup %v: %d", bad, st)
		}
	}
	for _, r := range []string{"api", "admin", "login", "docs", "healthz"} {
		body["workspace_slug"] = r
		if st, _, _ := c.do("POST", "/api/auth/signup", body, "same"); st != 400 {
			t.Fatalf("reserved slug %s accepted: %d", r, st)
		}
	}
	body["workspace_slug"] = slug
	if st, _, _ := c.do("POST", "/api/auth/signup", body, "http://localhost:5173"); st != 201 {
		t.Fatalf("signup via allowed origin: %d", st)
	}
	// session cookie works, flags are right
	u, _ := url.Parse(e.control.URL)
	ck := c.hc.Jar.Cookies(u)
	if len(ck) != 1 || ck[0].Name != "gwx_session" {
		t.Fatalf("cookies: %v", ck)
	}
	st, m, _ := c.do("GET", "/api/auth/me", nil, "")
	if st != 200 || m["workspace_slug"] != slug {
		t.Fatalf("me: %d %v", st, m)
	}
	// duplicate
	if st, _, _ := c.do("POST", "/api/auth/signup", body, "same"); st != 409 {
		t.Fatalf("duplicate signup: %d", st)
	}
	// logout kills the session server-side
	stolen := ck[0].Value
	if st, _, _ := c.do("POST", "/api/auth/logout", nil, "same"); st != 204 {
		t.Fatalf("logout: %d", st)
	}
	if st, _, _ := c.do("GET", "/api/auth/me", nil, ""); st != 401 {
		t.Fatalf("me after logout: %d", st)
	}
	req, _ := http.NewRequest("GET", e.control.URL+"/api/auth/me", nil)
	req.AddCookie(&http.Cookie{Name: "gwx_session", Value: stolen})
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("old session token still valid: %d", resp.StatusCode)
	}
	// login: wrong password / unknown user / right password
	login := func(email, pw string) int {
		st, _, _ := c.do("POST", "/api/auth/login", map[string]string{"email": email, "password": pw}, "same")
		return st
	}
	if login(slug+"@example.com", "wrong-password-1") != 401 || login("ghost"+rnd()+"@example.com", "whatever-password") != 401 {
		t.Fatal("bad login not rejected")
	}
	if login(strings.ToUpper(slug)+"@example.com", "correct-horse-battery") != 200 {
		t.Fatal("login failed")
	}
	if st, _, _ := c.do("GET", "/api/auth/me", nil, ""); st != 200 {
		t.Fatalf("me after login: %d", st)
	}
}

func TestTenantIsolation(t *testing.T) {
	e := setup(t, true)
	a, b := e.newClient(t), e.newClient(t)
	sa, sb := "a"+rnd(), "b"+rnd()
	a.signup(sa)
	b.signup(sb)

	st, ra, raw := a.do("POST", "/api/routes", map[string]any{"path_prefix": "/funds", "target_url": e.upstream.URL}, "same")
	if st != 201 {
		t.Fatalf("create: %d %s", st, raw)
	}
	id := ra["id"].(string)
	if ra["upstream_secret"] == "" || ra["upstream_secret"] == nil {
		t.Fatal("secret not returned on create")
	}
	if _, _, raw := a.do("GET", "/api/routes/"+id, nil, ""); strings.Contains(string(raw), "upstream_secret") || strings.Contains(string(raw), "secret_enc") {
		t.Fatal("secret leaked on read")
	}

	if st, _, raw := b.do("GET", "/api/routes", nil, ""); st != 200 || strings.TrimSpace(string(raw)) != "[]" {
		t.Fatalf("B list sees A's routes: %d %s", st, raw)
	}
	if st, _, _ := b.do("GET", "/api/routes/"+id, nil, ""); st != 404 {
		t.Fatalf("B read A's route: %d", st)
	}
	if st, _, _ := b.do("PATCH", "/api/routes/"+id, map[string]any{"is_active": false}, "same"); st != 404 {
		t.Fatalf("B edit A's route: %d", st)
	}
	if st, _, _ := b.do("DELETE", "/api/routes/"+id, nil, "same"); st != 404 {
		t.Fatalf("B delete A's route: %d", st)
	}
	// still intact for A, and still active
	st, m, _ := a.do("GET", "/api/routes/"+id, nil, "")
	if st != 200 || m["is_active"] != true {
		t.Fatalf("A's route damaged: %d %v", st, m)
	}
	// B can use the same prefix in their own workspace; no cross-talk on the data plane
	if st, _, _ := b.do("POST", "/api/routes", map[string]any{"path_prefix": "/funds", "target_url": e.upstream.URL}, "same"); st != 201 {
		t.Fatalf("B same prefix: %d", st)
	}
	if st, _, _ := a.do("POST", "/api/routes", map[string]any{"path_prefix": "/funds", "target_url": e.upstream.URL}, "same"); st != 409 {
		t.Fatalf("duplicate prefix: %d", st)
	}
	// unauthenticated access
	anon := e.newClient(t)
	if st, _, _ := anon.do("GET", "/api/routes", nil, ""); st != 401 {
		t.Fatalf("anon list: %d", st)
	}
}

func TestRouteValidation(t *testing.T) {
	e := setup(t, false) // no allowlist
	c := e.newClient(t)
	c.signup("v" + rnd())
	bad := []map[string]any{
		{"path_prefix": "/x", "target_url": "http://127.0.0.1:9"},
		{"path_prefix": "/x", "target_url": "http://localhost:9"},
		{"path_prefix": "/x", "target_url": "http://169.254.169.254"},
		{"path_prefix": "/x", "target_url": "http://10.0.0.5"},
		{"path_prefix": "/x", "target_url": "http://[::1]"},
		{"path_prefix": "/x", "target_url": "http://user:pw@example.com"},
		{"path_prefix": "/x", "target_url": "ftp://example.com"},
		{"path_prefix": "/x", "target_url": "file:///etc/passwd"},
		{"path_prefix": "x", "target_url": "https://example.com"},
		{"path_prefix": "/a/../b", "target_url": "https://example.com"},
		{"path_prefix": "/a//b", "target_url": "https://example.com"},
		{"path_prefix": "/", "target_url": "https://example.com"},
		{"path_prefix": "/x", "target_url": "https://example.com", "rate_limit_rpm": 0},
		{"path_prefix": "/x", "target_url": "https://example.com", "timeout_ms": 999999},
		{"path_prefix": "/x", "target_url": "https://example.com", "max_concurrent": 0},
		{"path_prefix": "/x", "target_url": "https://example.com", "cache_ttl_sec": -1},
		{"path_prefix": "/x", "target_url": "https://example.com", "bogus": 1},
	}
	for _, b := range bad {
		if st, _, raw := c.do("POST", "/api/routes", b, "same"); st != 400 {
			t.Errorf("%v accepted: %d %s", b, st, raw)
		}
	}
}

func TestProxyEndToEnd(t *testing.T) {
	e := setup(t, true)
	c := e.newClient(t)
	slug := "p" + rnd()
	c.signup(slug)

	st, r, raw := c.do("POST", "/api/routes", map[string]any{"path_prefix": "/funds", "target_url": e.upstream.URL + "/base", "timeout_ms": 2000}, "same")
	if st != 201 {
		t.Fatalf("create: %d %s", st, raw)
	}
	id, secret := r["id"].(string), r["upstream_secret"].(string)
	apiKey := c.mkKey(id, nil)

	get := func(path string, hdr map[string]string) (int, string) {
		req, _ := http.NewRequest("GET", e.data.URL+path, nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	st, body := get("/"+slug+"/funds/nav?x=1", map[string]string{"X-Gateway-Secret": "forged", "X-API-Key": apiKey})
	if st != 200 || !strings.Contains(body, "hello from upstream") {
		t.Fatalf("proxy: %d %s", st, body)
	}
	if e.lastPath != "/base/nav" {
		t.Errorf("prefix not stripped / base not joined: %q", e.lastPath)
	}
	if got := e.lastHeaders.Get("X-Gateway-Secret"); got != secret {
		t.Errorf("upstream saw secret %q, want the real one (client value must be replaced)", got)
	}
	if e.lastHeaders.Get("X-API-Key") != "" || e.lastHeaders.Get("X-Request-Id") == "" || e.lastHeaders.Get("X-Forwarded-For") == "" {
		t.Errorf("headers wrong: %v", e.lastHeaders)
	}

	// unknown workspace / unknown prefix / not on a segment boundary
	for _, p := range []string{"/nope" + rnd() + "/funds/x", "/" + slug + "/other", "/" + slug + "/fundsX/x", "/", "/" + slug} {
		if st, body := get(p, nil); st != 404 || !strings.Contains(body, `"error"`) {
			t.Errorf("%s: %d %s", p, st, body)
		}
	}
	if st, _ := get("/"+slug+"/funds/../x", nil); st != 400 {
		t.Errorf("dot segments: %d", st)
	}

	// longer prefix wins
	st, r2, _ := c.do("POST", "/api/routes", map[string]any{"path_prefix": "/funds/v2", "target_url": e.upstream.URL + "/v2"}, "same")
	if st != 201 {
		t.Fatal("create v2")
	}
	get("/"+slug+"/funds/v2/nav", map[string]string{"X-API-Key": c.mkKey(r2["id"].(string), nil)})
	if e.lastPath != "/v2/nav" {
		t.Errorf("longest prefix not used: %q", e.lastPath)
	}

	// body cap (1 KiB in this test)
	breq, _ := http.NewRequest("POST", e.data.URL+"/"+slug+"/funds/up", bytes.NewReader(make([]byte, 4096)))
	breq.Header.Set("X-API-Key", apiKey)
	resp, _ := http.DefaultClient.Do(breq)
	resp.Body.Close()
	if resp.StatusCode != 413 {
		t.Errorf("oversized body: %d", resp.StatusCode)
	}

	// edit and delete take effect immediately (Redis overwritten after commit)
	if st, _, _ := c.do("PATCH", "/api/routes/"+id, map[string]any{"is_active": false}, "same"); st != 200 {
		t.Fatal("deactivate")
	}
	if st, _ := get("/"+slug+"/funds/nav", map[string]string{"X-API-Key": apiKey}); st != 404 {
		t.Errorf("inactive route still served: %d", st)
	}
	c.do("PATCH", "/api/routes/"+id, map[string]any{"is_active": true}, "same")
	if st, _ := get("/"+slug+"/funds/nav", map[string]string{"X-API-Key": apiKey}); st != 200 {
		t.Errorf("reactivated route: %d", st)
	}
	if st, _, _ := c.do("DELETE", "/api/routes/"+id, nil, "same"); st != 204 {
		t.Fatal("delete")
	}
	if st, _ := get("/"+slug+"/funds/nav", nil); st != 404 {
		t.Errorf("deleted route still served (v2 should not match /funds): %d", st)
	}
}

func TestProxyRefusesPrivateTargetsAtRequestTime(t *testing.T) {
	// Route written straight to the DB (as if created before the allowlist changed):
	// the dialer must still refuse.
	e := setup(t, true)
	c := e.newClient(t)
	slug := "s" + rnd()
	c.signup(slug)
	key := c.mkKey(c.mkRoute("/x", e.upstream.URL, 60), nil)
	strict := setup(t, false) // same DB, proxy without allowlist
	if st, _ := hit(t, strict.data.URL, "/"+slug+"/x/y", key); st != 502 {
		t.Fatalf("private upstream reached: %d", st)
	}
}

func TestDocs(t *testing.T) {
	e := setup(t, false)
	for _, p := range []string{"/docs", "/docs/openapi.yaml", "/healthz"} {
		resp, err := http.Get(e.control.URL + p)
		if err != nil || resp.StatusCode != 200 {
			t.Errorf("%s: %v %v", p, err, resp)
		}
	}
}

func prefixes(cidrs []string) []netip.Prefix {
	var out []netip.Prefix
	for _, c := range cidrs {
		out = append(out, netip.MustParsePrefix(c))
	}
	return out
}

// Review H-1: repeated failed logins for one email get 429 before any hashing.
func TestLoginLockoutAfterRepeatedFailures(t *testing.T) {
	e := setup(t, false)
	c := e.newClient(t)
	email := c.signup("u" + rnd())
	last := 0
	for i := 0; i < 12; i++ {
		last, _, _ = c.do("POST", "/api/auth/login", map[string]string{"email": email, "password": "wrong-password-123"}, "same")
	}
	if last != 429 {
		t.Fatalf("expected 429 after repeated failures, got %d", last)
	}
	if st, _, _ := c.do("POST", "/api/auth/login", map[string]string{"email": email, "password": "correct-horse-battery"}, "same"); st != 429 {
		t.Fatalf("locked email must stay locked even with the right password, got %d", st)
	}
}
