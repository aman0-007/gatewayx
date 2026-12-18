# GateWayX security and correctness review (Step 11, Phase 1)

Scope: read-only audit of the code on branch `step-11-review-and-fix` against SPEC sections 1, 5, 6, 7.
Method: code reading only. Tests, govulncheck, npm audit and lint were **not** run. No CI output was supplied, so none is included.
Status: H-1 and H-2 fixed in Phase 2. Phase 3 fixed M-1, M-2, M-3, M-4, M-5, M-7 and most Low findings (see each entry). Still open: M-6 and M-8 (Deferred, need decisions); Won't fix: L-2, L-6, L-13, L-14 and parts of L-15.
All paths are under `backend/` unless noted. Line numbers are for this commit.

**Note:** `scripts/smoke-test.sh` and `.github/workflows/ci.yml` do not exist on this branch (`git ls-files` finds neither). Phase 2 regression tests will be Go tests unless those files are added.

## Summary

| Severity | Count |
| :--- | :--- |
| Critical | 0 |
| High | 2 |
| Medium | 8 (6 fixed, 2 deferred) |
| Low | 15 (10 fixed, 1 partly, 4 won't fix) |

## Verified clean (no finding)

- **Tenant isolation:** every control-plane sqlc query takes `user_id` or joins `routes.user_id` (`database/queries/*.sql`). `ownedRoute`, `revokeKey`, `statsTraffic` (route_id filter re-checked with `GetRouteByUser`), recent logs and the SSE hub (keyed by session user) all scope to the session user. Not-yours and missing give the same 404. No IDOR found.
- **API keys:** `crypto/rand` 256-bit keys (`api/keys.go:251`), SHA-256 only stored, raw key returned once, never logged. Revoke commits to PostgreSQL, then overwrites Redis with retries (`keycache.go:256`). Cache fills use `SET NX`.
- **Secrets:** AES-256-GCM with a fresh random nonce per seal (`secrets/secrets.go`), key length validated at startup (`config.go:125`). Upstream secret is returned only on create. Client `X-Gateway-Secret` and `X-API-Key` are deleted before injection (`proxy.go:83-87`).
- **SSRF:** per-connection check in the dialer `Control` hook on the resolved IP (`ssrf.go:98`), `Unmap()` handles IPv4-mapped IPv6, `Proxy: nil`, redirects are passed through not followed, DNS rebinding is covered. The create/update check is advisory only.
- **Sessions:** 256-bit random token, Redis key is its SHA-256, new session on every login (old one destroyed), HttpOnly + Secure (default true) + SameSite=Lax, Redis failure gives 503.
- **CSRF/CORS:** `originCheck` covers every POST/PATCH/DELETE under the `/api` group, missing Origin is refused, no CORS headers and no wildcard matching.
- **Rate limiter Lua** matches SPEC section 5 byte for byte. Request IDs are UUIDs, key naming is `ratelimit:<route>:<hash>`, Retry-After is ceiled to at least 1.
- **Cache:** only 200 GET, refused with Authorization/Cookie/Range, Set-Cookie, `Vary: *`, private/no-store/no-cache. Key has route ID, config version, sorted query and Vary values. Followers only reuse a leader response with the same Vary ID. A leader aborted mid-body panics before `entry()`, so no partial body is stored.
- **Percentile and histogram math**, upsert merge SQL, query strings never logged (only `URL.Path`), panic recovery returns a generic 500, errors never expose internals.
- **Docker publish:** compose binds all published ports to 127.0.0.1.

---

## High

### H-1 No throttling on control-plane auth; unauthenticated 64 MiB argon2 per request
- **Status: Fixed.** New `api/throttle.go`: 30 login+signup requests/min per IP (429 + Retry-After), 10 failed logins per email per 15 min (429, checked before hashing, cleared on success), and at most 4 concurrent argon2 operations (503 if none frees within 2 s). Tests: `TestAuthThrottle*` (unit) and `TestLoginLockoutAfterRepeatedFailures` (needs `TEST_DATABASE_URL`/`TEST_REDIS_URL`; skipped otherwise). Limits: the IP is the TCP peer (the control plane has no trusted-proxy setting, so behind a proxy all users share one budget); an attacker can lock a known email out for 15 min (accepted trade-off); state is per instance. `docs/openapi.yaml` updated with 429/503.
- **Where:** `api/server.go:59-108` (no limiter on `/api/auth/*`), `api/auth.go:38` (signup), `api/auth.go:84` (login), `api/password.go:14-16` (64 MiB, t=2), `cmd/gateway/main.go:129-135` (shield wraps only the data plane).
- **Problem:** nothing limits login or signup attempts per IP or per account. Every attempt, including unknown emails and signups that later fail with 409, runs argon2id with 64 MiB.
- **Why it matters:** (1) unlimited online password guessing; (2) 100 parallel requests allocate about 6.4 GiB in the same process that serves the data plane, so an anonymous caller can OOM the whole gateway (SPEC section 7 item 7 expects the control plane not to take the data plane down); (3) unlimited account creation.
- **Fix:** add a small per-IP limiter (reuse `shield` failed-auth counting or an in-memory window) on login/signup, a per-email failed-login counter in Redis or memory, and a semaphore capping concurrent argon2 hashes (for example `runtime.NumCPU()`), returning 429/503 when full. Regression test: concurrent login flood stays within the cap, and N+1 failed logins get 429.

### H-2 Anonymous request can poison a whole log batch
- **Status: Fixed.** `sanitizePath` in `logger/logger.go` strips NUL, replaces invalid UTF-8 and truncates on a rune boundary. Tests: `TestSanitizePathIsSafeForPostgres`, `TestMiddlewareStoresSafePathForNULRequest` (fail to compile without the fix because `sanitizePath` does not exist; the Postgres rejection itself was not reproduced against a live database).
- **Where:** `logger/logger.go:405-408` (path taken from `req.URL.Path`, truncated by bytes), `logger/pgstore.go` `InsertLogs` (COPY), `request_logs.path TEXT` (migration 000004).
- **Problem:** `GET /%00` or `/%ff` gives a path with a NUL or invalid UTF-8. PostgreSQL rejects both in `TEXT`, so the whole COPY of up to `LOG_BATCH_SIZE` (200) rows fails and `writer()` drops the batch (`logger.go:212`). Byte truncation at 2048 can also cut a multi-byte rune. Not reproduced yet (no tests run in Phase 1); Phase 2 test will prove it.
- **Why it matters:** one cheap unauthenticated request per 500 ms erases other tenants' request log rows (and abuse evidence). Drops are counted but the counter is never logged or exposed (see L-9).
- **Fix:** sanitize the path before recording: `strings.ToValidUTF8(path, "\uFFFD")`, drop NUL, and truncate on a rune boundary. Test: record an entry with `\x00` and `\xff` paths, assert the sanitized value is valid UTF-8 without NUL.

---

## Medium

### M-1 PostgreSQL fallback calls on the data plane have no timeout
- **Status: Fixed. 2 s timeout on the PostgreSQL fallback queries (`keycache.go`, `routecache.go`). No automated test (needs a stalled database).**
- **Where:** `keycache/keycache.go:76`, `routecache/routecache.go:96` (and `:120` Refresh). They use the raw request context; the route timeout is applied later (`proxy.go:156`).
- **Problem:** if Redis is down and PostgreSQL accepts connections but stalls (or the 20-connection pool is saturated), requests wait until the client gives up. SPEC section 5 says Redis+PG failure should fail closed with 503.
- **Fix:** wrap these two queries in `context.WithTimeout(ctx, DepTimeout)` (pass the timeout into `keycache.New`/`routecache.New`, which already receive one). Test with a stub query that blocks.

### M-2 Client disconnects trip the circuit breaker
- **Status: Fixed. `abortedByClient` in `proxy/proxy.go`: an abort caused by a cancelled client context no longer counts as an upstream failure (route timeouts still do). Test: `TestAbortedByClient` (unit; the full mid-body abort path is not covered).**
- **Where:** `proxy/proxy.go:186-189`.
- **Problem:** `ReverseProxy` panics with `http.ErrAbortHandler` on any copy error, including a client that stops reading (stdlib `reverseproxy.go:611-615`). `success` stays false and `done(false)` counts it as an upstream failure.
- **Why it matters:** an API key holder aborting a few large responses opens the breaker, so every other client of that route gets 503 for `BREAKER_OPEN_DURATION`.
- **Fix:** in the deferred function, treat a panic whose cause is `ErrAbortHandler` with `r.Context().Err() == context.Canceled` as success (or not counted). Test with a client that cancels mid-body.

### M-3 Live log stream outlives the session
- **Status: Fixed. Stream re-checks the session on every 15 s heartbeat (ends on a definite "no session"; a Redis error does not end it) and ends after 1 h. No automated test (needs Redis and a 15 s wait).**
- **Where:** `api/stream.go:16-45`.
- **Problem:** the session is checked only on connect. Logout, expiry, or Redis session deletion do not close the stream; there is no maximum lifetime.
- **Why it matters:** a stolen/ended session keeps receiving the tenant's request paths and client IPs.
- **Fix:** on each heartbeat re-check the session (`s.sess.get`) and return when it is gone; add a max stream age (for example 1 h; the client reconnects).

### M-4 Unauthenticated slug lookups write arbitrary keys to Redis and hit PostgreSQL
- **Status: Fixed. `validSlug` check before any lookup (`proxy.go`) and `MaxHeaderBytes` 32 KB (`httpx.go`). Tests: `TestValidSlug`, `TestJunkSlugNeverReachesRouteLookup`.**
- **Where:** `proxy/proxy.go:112-118`, `routecache/routecache.go:96-110` (negative entry for any slug), `httpx/httpx.go:26` (no `MaxHeaderBytes`, default 1 MB).
- **Problem:** `slug` is not validated before lookup. A request to `/<very long or random slug>/x` costs a PostgreSQL query and stores a Redis key named after the slug for 10 s.
- **Fix:** reject slugs that do not match the signup slug format (`slugRe`, move it to a shared place) with 404 before any lookup; set `MaxHeaderBytes` (for example 32 KB) in `NewServer`.

### M-5 Shield tracks IPv6 per address and fails open when its tables fill
- **Status: Fixed. IPv6 is tracked per /64 (`limitKey`) in the burst, auth-fail and connection tables; full tables evict expired entries before failing open. Test: `TestIPv6TrackedPerSlash64`.**
- **Where:** `shield/shield.go:148-180` (`ClientIP`), `:225-228`, `:263-266`, `:287-290` (`maxTracked`).
- **Problem:** an attacker with an IPv6 /64 (or any large address space) gets a fresh burst and auth-fail budget for every address, and can fill the 200k-entry tables so new IPs are no longer tracked at all (`cUntracked`). Every unauthenticated 401 also becomes a `request_logs` row.
- **Fix:** key IPv6 limits by /64 (`netip.PrefixFrom(ip,64).Masked().Addr()`) in `check`, `AuthFailed` and the connection counter. When a table is full, evict expired entries first before giving up.

### M-6 Response cache can fill Redis, which also holds sessions and rate limits
- **Status: Deferred. Needs a decision: Redis `maxmemory` is Docker config (out of scope for this pass) and a per-route cap on cached variants changes cache behavior.**
- **Where:** `cache/cache.go:204-217` (every distinct query string stores up to 1 MB), `docker-compose.yml:19-26` (Redis has no `maxmemory`).
- **Problem:** a key holder on a cached route can request unique query strings until Redis runs out of memory; sessions, key cache and rate-limit state share that instance.
- **Fix (app side):** limit the number of distinct cached variants per route (counter key with TTL) or cap cached query length. **Fix (ops):** set `maxmemory` and `volatile-lru` in the Redis container. The compose change is Docker config; I propose **Deferred** unless you want it.

### M-7 Graceful shutdown can cut off the data plane
- **Status: Fixed. Servers shut down in parallel and `Hub.Close` (registered with `RegisterOnShutdown` on the control plane) ends live streams. Test: `TestCloseSignalsStreamsAndIsIdempotent`.**
- **Where:** `cmd/gateway/main.go:146-150`.
- **Problem:** both servers share one 5 s context and shut down one after another, control plane first. Open SSE streams never finish, so they consume the whole budget and the data plane's `Shutdown` starts with an expired context, which stops waiting for in-flight requests. Their log rows and counters may be lost before `rec.Close()`.
- **Fix:** shut the servers down in parallel, and end SSE handlers on shutdown (`BaseContext` cancelled at shutdown, or `Server.RegisterOnShutdown` closing a channel the stream selects on).

### M-8 Signup reveals whether an email or workspace exists
- **Status: Deferred. Needs a product decision (generic signup response vs. email verification). H-1 now rate-limits the endpoint, which limits bulk enumeration.**
- **Where:** `api/auth.go:71` (409 "email or workspace_slug already taken").
- **Problem:** combined with H-1 (no throttling) this lets anyone enumerate registered emails. Login itself is constant-time and uniform (good).
- **Fix:** accept that slugs are public, but do not reveal email existence: return the same generic 409 only for slug conflicts and, for an email conflict, a generic response (or require email verification). At minimum rate-limit it (H-1). Needs a product decision.

---

## Low

- **L-1 Rate-limit fallback is triggered by client cancellations.** `ratelimit/ratelimit.go:64-72`: a Redis error caused by the request's own cancelled context sets `skipUntil`, so the next 500 ms use the in-memory limiter whose counters are separate from Redis. A key holder can get up to 2x its limit. Fix: do not back off when `ctx.Err() != nil`. **Resolution (Fixed):** `ratelimit.go`: a cancelled caller context no longer triggers the fallback limiter.
- **L-2 Singleflight followers ignore their own cancellation and wait on the leader's client.** `cache/cache.go:104-112`: followers block inside `Do` until the leader (including its slow-reading client) finishes, bounded by the route timeout and `WriteTimeout`. Fix: use `DoChan` and select on `r.Context().Done()`. **Resolution (Won't fix):** `Do` runs the leader in the caller's goroutine; switching to `DoChan` would make the leader write to a `ResponseWriter` from another goroutine. Waiting is bounded by the route timeout.
- **L-3 No idle session expiry.** `api/session.go:39-56`: fixed 7-day TTL from creation (absolute only), never refreshed on use, no per-user session index to revoke all sessions. Fix: sliding or idle TTL, or document the choice. **Resolution (Fixed):** Idle timeout is now sliding (`GETEX` on every use, `SESSION_TTL_SEC` = idle) plus a 30-day absolute cap stored in the session. No per-user session index (not needed without password change).
- **L-4 Logout reports success when Redis is down.** `api/session.go:84` ignores the delete error, so the cookie is cleared but the session lives on in Redis until its TTL. Fix: return 503 on delete error. **Resolution (Fixed):** Logout returns 503 if the server-side delete fails (cookie is still cleared). `openapi.yaml` updated.
- **L-5 Client-IP headers are forwarded to upstreams.** `proxy/proxy.go:83-89`: `X-Real-IP`, `True-Client-IP`, `X-Client-IP` from the client pass through, and `SetXForwarded` records the TCP peer, not the shield's trusted client IP (so behind a trusted proxy the upstream sees the proxy). Fix: delete those headers and set `X-Forwarded-For` from `shield.IPFrom`. **Resolution (Fixed):** `X-Real-Ip`, `True-Client-Ip`, `X-Client-Ip` are removed and `X-Forwarded-For` carries the shield-resolved client IP.
- **L-6 Encoded slashes are decoded before forwarding.** `proxy/proxy.go:79`: `%2F` in the path reaches the upstream as `/`. Traversal is blocked (`.`/`..` segments rejected after decoding, `:106-111`), so this is a fidelity issue only. Fix: use `EscapedPath` for matching/forwarding or document it. **Resolution (Won't fix):** Fidelity issue only; no traversal. Matching on the decoded path is intentional.
- **L-7 `UPSTREAM_ALLOW_CIDRS` overrides every block, including cloud metadata.** `ssrf/ssrf.go:36-42`: allow list is checked first. It is operator-only, but a broad CIDR (for example `169.254.0.0/16`, or `0.0.0.0/0`) is accepted without warning. Fix: refuse or warn at startup for ranges overlapping loopback/link-local/metadata. **Resolution (Fixed):** `config.Load` rejects `UPSTREAM_ALLOW_CIDRS` ranges that contain a cloud metadata address (this also rejects `0.0.0.0/0`).
- **L-8 Config accepts risky values silently.** `config/config.go:131-135` (`ALLOWED_ORIGINS` is not parsed, so `*` or a bare host is accepted and never matches), `:190-195` (`TRUSTED_PROXIES=0.0.0.0/0` allowed), `:172-180` (`SHIELD_*=0` disables protections), `COOKIE_SECURE=false`. Fix: validate origins as `scheme://host[:port]`, reject wildcard, log a startup warning for each weakened protection. **Resolution (Fixed):** `ALLOWED_ORIGINS` must be `http(s)://host[:port]` (no wildcard); `TRUSTED_PROXIES` with a /0 is rejected; weakened settings (`COOKIE_SECURE=false`, shield limits set to 0, shield allowlist) log a startup warning. Test: `TestConfigRejectsRiskySettings`.
- **L-9 Dropped-row counter is never reported.** `logger/logger.go:122` `Dropped()` has no caller; drops are only visible as a warning on insert failures (full-channel drops are silent). SPEC says "dropped and counted". Fix: log the delta once a minute (the shield already does this). **Resolution (Fixed):** The recorder logs the number of dropped rows every stats flush (10 s) when it grows. Test: `TestDroppedRowsAreLogged`.
- **L-10 Error details are never logged.** `api/routes.go:294`, `api/auth.go:74`, `api/auth.go:114` log only the request ID, not the error class, which makes incidents undebuggable. Fix: log the `pgconn.PgError.Code` or error type (never values or SQL args). **Resolution (Fixed):** Errors log `err_class` (PostgreSQL error code or Go type), never values.
- **L-11 `/healthz` is public and says which dependency is down** (`api/server.go:110-122`). Fix: return only `ok`/`unavailable`, or keep detail in logs. **Resolution (Fixed):** `/healthz` returns a generic `unavailable`; the failing dependency is logged.
- **L-12 No browser hardening headers on control-plane responses** (`X-Content-Type-Options: nosniff`, `Cache-Control: no-store` on `/api/*`, `Referrer-Policy`, frame protection). Only `/docs` sets a CSP. Fix: one small middleware. **Resolution (Fixed):** `securityHeaders` middleware: nosniff, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`, and `Cache-Control: no-store` on `/api/*`.
- **L-13 Middleware order differs from SPEC section 1.** `cmd/gateway/main.go:118`: RequestID, logger, Recover, shield, proxy. SPEC lists Recover outermost. Behavior is arguably better (a recovered panic is logged as 500), but a panic in the logger itself is not recovered. Fix: either update the SPEC or wrap an outer Recover as well. **Resolution (Won't fix):** Intentional and commented in `main.go`: logging sits outside Recover so recovered panics are logged as 500. SPEC section 1 should be updated to say so (docs change left to you).
- **L-14 Stats and "top limited IPs" omit shield decisions.** `logger/logger.go:415` counts only requests with a matched route, and `TopLimitedIPs` filters `user_id = $1`; shield 429s and 404s have no user/route, so tenants never see banned IPs. Not a security issue; document or accept. **Resolution (Won't fix):** By design: stats are per route, and shield rejections have no tenant.
- **L-15 Misc hygiene.** Reserved slug list is short (`api/auth.go:21`; consider `www`, `static`, `assets`, `signup`, `metrics`, `health`, `app`); GCM ciphertext has no AAD binding to the route (`secrets/secrets.go`); `resilience.Registry` keeps entries for deleted routes (`resilience.go:49`); `request_logs` retention is one unbatched DELETE (`queries/logs.sql:18`); the data plane does not override the write deadline for long streamed responses as SPEC section 7 says (`WriteTimeout` 30 s applies, `httpx.go:26`); no cap on keys per route or per user. **Resolution (Partly fixed):** Reserved slugs extended (`www, static, assets, signup, metrics, health, app`). Won't fix: GCM AAD binding (would invalidate stored secrets). Deferred: registry cleanup for deleted routes, batched log retention delete, data-plane write-deadline override for long streams, key count caps.

---

## Test status

Unit tests for the Phase 2 and Phase 3 changes pass with `go test -race` in the changed packages (`logger`, `proxy`, `shield`, `config`, `logstream`, `api`). Integration tests in `internal/api` (including `TestLoginLockoutAfterRepeatedFailures` and the sliding-session change) are skipped without `TEST_DATABASE_URL` and `TEST_REDIS_URL`, so they have not run here; CI must run them.

## Not assessed

- Frontend (React) code and `npm audit`; Go dependency vulnerabilities (`govulncheck`); race detector; load behavior. These are for CI or a later pass.
