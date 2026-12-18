# GateWayX

**GateWayX** is a multi-tenant, self-hosted API Gateway, Reverse Proxy, and Rate-Limiting Control Plane built with **Go, Redis, PostgreSQL, and React (TypeScript)**.

It sits in front of developers' backend APIs as a single, protected front door, providing API key authentication, distributed sliding-window rate limits, circuit breaking, response caching, and Layer 7 abuse protection, with near real-time traffic analytics in a web dashboard.

> **Status:** Design specification. Performance and security properties described here must be verified by tests.

---

## 1. Architecture Overview

GateWayX is split into two logical planes inside a single Go codebase, served on separate ports:

1. **Data Plane (Reverse Proxy):** Handles live traffic. Reads route configs, API key hashes, cached responses and rate-limit counters from Redis, falling back to PostgreSQL for routes and keys on a cache miss. Only the IP/key blocklist and fallback limiter live in Go memory.
2. **Control Plane (Management API & React Dashboard):** Handles developer authentication, route management, API key lifecycle and analytics, backed by PostgreSQL.

The latency target is under 2 ms of added overhead at p50 on a local network. This is a goal to benchmark, not a measured result.

```text
[ End Client / App ]
        │  HTTPS + X-API-Key: gwx_live_...
        ▼
[ GateWayX Data Plane (Go) ]
   ├── 1. Panic Recovery (outermost)
   ├── 2. Request ID + Async Logging wrapper (records every outcome)
   ├── 3. L7 Shield (IP throttling, timeouts, body caps, L1 blocklist)
   ├── 4. Route Resolution (workspace slug + longest path prefix)
   ├── 5. API Key Auth (SHA-256: Redis → PostgreSQL fallback)
   ├── 6. Rate Limiter (Redis Lua sliding-window log)
   ├── 7. Response Cache (eligible GETs only)
   ├── 8. Per-Route Bulkhead (concurrency cap)
   ├── 9. Circuit Breaker (Closed → Open → Half-Open)
   └── 10. Reverse Proxy (httputil.ReverseProxy + SSRF-safe Transport)
        │
        ├──▶ [ User A's backend ]
        └──▶ [ User B's backend ]
```

The order matters: unauthenticated or rate-limited requests never take a bulkhead slot, and cache hits don't need one.

**Deployment scope (v1):** one gateway instance. With several instances, rate limits stay shared through Redis, but blocklists, bulkheads, circuit breakers and counters are per instance, and the live feed would need Redis Pub/Sub.

---

## 2. Tech Stack

| Layer | Technology | Role |
| :--- | :--- | :--- |
| **Backend & Proxy** | Go (`net/http`, `httputil.ReverseProxy`), `chi` v5 | Reverse proxy and Control Plane REST API |
| **Rate Limit & Cache** | Redis + `redis/go-redis/v9` + Lua | Sliding-window logs, route cache, key cache, response cache |
| **Primary Database** | PostgreSQL + `jackc/pgx/v5` + `sqlc` | Tenants, routes, hashed keys, logs, stats |
| **Fault Tolerance** | `sony/gobreaker` | Downstream circuit breaking |
| **Frontend Dashboard** | React + TypeScript + Vite + Tailwind CSS | Developer control plane UI |
| **Charts & Live Feed** | Recharts + Server-Sent Events (SSE) | Metrics, latency percentiles, live log stream |
| **Infrastructure** | Docker & Docker Compose | Local deployment |
| **TLS** | Caddy, Nginx or a load balancer | Terminates HTTPS in front of GateWayX |

---

## 3. Database Schema (PostgreSQL)

### `users`

```sql
CREATE TABLE users (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email          TEXT UNIQUE NOT NULL,
    workspace_slug TEXT UNIQUE NOT NULL, -- reserved words (api, admin, login) rejected
    password_hash  TEXT NOT NULL,        -- argon2id
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### `routes`

```sql
CREATE TABLE routes (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    path_prefix         TEXT NOT NULL,      -- '/funds' is exposed as /aman/funds/*
    target_url          TEXT NOT NULL,      -- validated, see Security
    upstream_secret_enc BYTEA,              -- encrypted shared secret
    rate_limit_rpm      INT NOT NULL DEFAULT 60  CHECK (rate_limit_rpm > 0),
    cache_ttl_sec       INT NOT NULL DEFAULT 0   CHECK (cache_ttl_sec >= 0),
    max_concurrent      INT NOT NULL DEFAULT 200 CHECK (max_concurrent > 0),
    timeout_ms          INT NOT NULL DEFAULT 5000 CHECK (timeout_ms > 0),
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, path_prefix),
    UNIQUE (id, user_id)
);
```

### `api_keys`

> Raw keys (`gwx_live_...`) are generated with `crypto/rand`, shown **once**, and never stored. Only the SHA-256 hash and a short display prefix are persisted.

```sql
CREATE TABLE api_keys (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID NOT NULL,
    route_id       UUID NOT NULL,
    name           TEXT NOT NULL,
    key_prefix     TEXT NOT NULL,
    key_hash       TEXT UNIQUE NOT NULL,
    rate_limit_rpm INT CHECK (rate_limit_rpm > 0), -- NULL = use route default
    is_revoked     BOOLEAN NOT NULL DEFAULT FALSE,
    last_used_at   TIMESTAMPTZ,                    -- updated in batches
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- a key can only belong to a route owned by the same user
    FOREIGN KEY (route_id, user_id) REFERENCES routes(id, user_id) ON DELETE CASCADE
);
```

### `request_logs` (sampled under load)

```sql
CREATE TABLE request_logs (
    id          BIGSERIAL PRIMARY KEY,
    user_id     UUID REFERENCES users(id) ON DELETE CASCADE,  -- NULL if unmatched
    route_id    UUID REFERENCES routes(id) ON DELETE SET NULL,
    api_key_id  UUID REFERENCES api_keys(id) ON DELETE SET NULL,
    request_id  TEXT NOT NULL,
    method      TEXT NOT NULL,
    path        TEXT NOT NULL,   -- query string is not logged
    status_code INT NOT NULL,
    latency_ms  INT NOT NULL,
    cache_hit   BOOLEAN NOT NULL DEFAULT FALSE,
    client_ip   INET,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX ON request_logs (route_id, created_at DESC);
CREATE INDEX ON request_logs (user_id, created_at DESC);
```

Rows older than 30 days are deleted by a scheduled job.

### `route_stats_minute` (totals and latency)

```sql
CREATE TABLE route_stats_minute (
    route_id        UUID NOT NULL REFERENCES routes(id) ON DELETE CASCADE,
    bucket_start    TIMESTAMPTZ NOT NULL,
    status_code     INT NOT NULL,
    requests        BIGINT NOT NULL,
    cache_hits      BIGINT NOT NULL,
    latency_buckets BIGINT[] NOT NULL, -- histogram for p50/p95/p99
    PRIMARY KEY (route_id, bucket_start, status_code)
);
```

Counters are aggregated in memory for every routed request and flushed periodically, so dropped log rows don't skew totals. A crash can lose the unflushed interval. Percentiles are estimates from the histogram.

---

## 4. End-to-End Request Flow

### Step 1: One-Time Tenant Setup

1. **Aman** signs up in the dashboard (workspace slug `aman`).
2. He registers `https://aman-backend.example.com` under `/funds` with a limit of `60 req/min` and an optional cache TTL such as `30s`.
3. He generates an API key scoped to that route.
4. GateWayX saves the route and key hash to PostgreSQL, then updates Redis.
5. Aman configures his backend to require the shared secret header that GateWayX injects.

### Step 2: Live Client Request

1. A client calls `https://api.gatewayx.com/aman/funds/nav` with `X-API-Key: gwx_live_...`.
2. **Shield:** checks the blocklist, per-IP limits and header/body limits.
3. **Route match:** resolves `aman` + `/funds`. Unknown routes return `404`.
4. **Auth:** hashes the key and checks Redis, then PostgreSQL. Missing, unknown or revoked keys return `401`. A key for another route returns `403`.
5. **Rate limit:** over the limit returns `429` with `X-RateLimit-Limit`, `X-RateLimit-Remaining` and `Retry-After`. Cache hits count toward the limit.
6. **Cache lookup:** an eligible fresh response is served with `X-Cache: HIT`.
7. **Bulkhead and breaker:** a full route or open circuit returns `503`.
8. **Proxy:** strips `X-API-Key`, hop-by-hop headers and any client-supplied gateway secret; sets `X-Request-ID`, forwarding headers and the real secret; forwards to `/nav` within `timeout_ms`.
9. **Return and log:** streams the response, stores it if cacheable (`X-Cache: MISS`), and records counters and a log entry without blocking.

---

## 5. What Redis Does

### Sliding-window log rate limiting

The key is `ratelimit:<route_id>:<api_key_hash>`. The script uses Redis server time and a gateway-generated unique request ID, so simultaneous requests don't overwrite each other.

```lua
-- KEYS[1] = rate key
-- ARGV[1] = limit, ARGV[2] = window in ms, ARGV[3] = unique request ID
local t = redis.call('TIME')
local now = t[1] * 1000 + math.floor(t[2] / 1000)
local limit, window = tonumber(ARGV[1]), tonumber(ARGV[2])

redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now - window)
local count = redis.call('ZCARD', KEYS[1])

if count < limit then
  redis.call('ZADD', KEYS[1], now, ARGV[3])
  redis.call('PEXPIRE', KEYS[1], window)
  return {1, limit - count - 1, 0}          -- allowed, remaining, retry ms
end

local oldest = redis.call('ZRANGE', KEYS[1], 0, 0, 'WITHSCORES')
return {0, 0, tonumber(oldest[2]) + window - now}
```

Cost is O(log N + M) per check, and memory is O(limit) per active key.

### Route and API key cache

* Entries have a 60s TTL. Unknown keys are cached as "not found" for 10s.
* On revoke or edit, the Control Plane commits to PostgreSQL first, then **overwrites** the Redis entry with the new state. Cache fills use `SET NX`, so an older read can't replace it.
* If the Redis update fails, it is retried; the TTL bounds how long stale data can survive.

### Failure behavior

| Failure | Behavior |
| :--- | :--- |
| Redis down, rate limiting | Fall back to a per-instance in-memory limiter |
| Redis down, authentication | Verify against PostgreSQL (with a bounded connection pool) |
| Redis and PostgreSQL both down | **Fail closed** with `503` |
| Redis down, response cache | Skip the cache |

Redis calls use short timeouts so an outage doesn't stall requests.

---

## 6. Response Cache

This is a single-location response cache, not a CDN.

* **Key:** hash of route ID, route config version, method, path, sorted query string and the request headers named by `Vary`.
* **Only cached:** `200` responses to `GET` requests, up to 1 MB.
* **Never cached:** requests with `Authorization` or `Cookie`; responses with `Set-Cookie`, `Vary: *`, or `Cache-Control: private`, `no-store` or `no-cache`.
* **TTL:** the lower of `cache_ttl_sec` and the upstream `max-age`.
* **Stampedes:** concurrent misses for one key are collapsed with `singleflight`.
* `ETag` / `If-None-Match` requests can be answered with `304`.

Enable caching only for responses that are the same for every client of the route.

---

## 7. How GateWayX Protects Itself

All traffic passes through GateWayX, so an attack on **User A** must not crash the gateway or starve **User B**:

1. **IP / CIDR throttling:** a `net.Listener` wrapper caps open connections per IP, and burst limits temporarily ban abusive addresses.
2. **L1 block cache:** banned clients are rejected from Go memory without touching Redis.
3. **Slowloris and payload floods:** strict timeouts and body size caps.
4. **Response caching:** eligible repeated `GET` traffic is served from Redis, not the upstream. Authentication and rate limits still apply.
5. **Per-route bulkheads:** a slow or flooded route fills only its own slots.
6. **Non-blocking logging:** a bounded channel protects PostgreSQL during spikes.
7. **Control plane separation:** the dashboard has its own port or subdomain, so a key can still be revoked during a data plane spike. Both share one process in v1, so this is not full isolation.

The details follow.

### Upstream (SSRF) protection

* `target_url` must be `http` or `https`, without embedded credentials.
* The Transport's dialer checks the **resolved IP on every connection**, which also covers DNS rebinding.
* Loopback, private, link-local, multicast, unspecified and cloud metadata addresses are blocked.
* The operator can allow specific private backends with `UPSTREAM_ALLOW_CIDRS`. Tenants cannot change it.
* The Transport ignores environment HTTP proxies.

### Proxy headers

* Use `ReverseProxy.Rewrite` with `SetXForwarded`, not the deprecated `Director`.
* The client IP is read from `X-Forwarded-For` only when the connection comes from a configured `TRUSTED_PROXIES` address.

### Abuse protection

* Per-IP connection and burst limits, with temporary IP bans. Bans are not based on `User-Agent` alone. Thresholds are configurable because many users can share one IP.
* Failed authentication attempts are limited per IP.
* The L1 blocklist avoids Redis calls for banned IPs. A rate-limited key is blocked locally only until its `Retry-After` time.
* `ReadHeaderTimeout`, `ReadTimeout` (slow bodies), `WriteTimeout`, `IdleTimeout` and upstream `ResponseHeaderTimeout`.
* `http.MaxBytesReader` caps bodies at 2 MB by default.
* SSE and other long responses override the write deadline with `http.ResponseController`.
* Per-route bulkheads limit how much one slow backend can consume. Tenants still share CPU, file descriptors, Redis and PostgreSQL.
* Logging uses a bounded channel; excess rows are dropped and counted.

### Dashboard authentication

* Server-side sessions in `HttpOnly`, `Secure`, `SameSite=Lax` cookies.
* State-changing requests verify the `Origin` header (CSRF protection).
* Every query is scoped to the session's user. SSE uses the same session cookie.

> **Scope:** This mitigates some Layer 7 abuse. It is not full DDoS protection; volumetric and network-level attacks must be handled upstream.

---

## 8. Frontend Dashboard & Analytics

* **Overview:** total requests, error rate, cache hit ratio, active routes and keys. Shield drops are gateway-wide and shown only to the operator.
* **Traffic Charts:** `2xx`, `401/403`, `429` and `5xx` over time.
* **Latency:** estimated p50, p95 and p99 per route.
* **Route Manager:** target URL, Active/Paused status, cache TTL, rate limit and circuit breaker state.
* **API Key Manager:** create (one-time copy), view prefix and last used time, revoke.
* **Live Log Stream:** SSE feed of the tenant's own requests, plus their top rate-limited IPs.

---

## 9. Project Structure

```text
gatewayx/
├── docker-compose.yml
├── Makefile                      # migrate-up, test, load-test
├── .env.example
├── mock-upstream/                # Small test API
├── backend/
│   ├── cmd/gateway/main.go       # Data Plane + Control Plane
│   ├── internal/
│   │   ├── config/               # Env parsing & validation
│   │   ├── database/             # Migrations & sqlc queries
│   │   ├── shield/               # Conn limits, IP bans, body caps
│   │   ├── cache/                # GET response cache
│   │   ├── proxy/                # ReverseProxy, SSRF-safe transport, breaker
│   │   ├── ratelimit/            # Redis client, fallback limiter, Lua script
│   │   ├── middleware/           # Recovery, logging, auth, bulkhead
│   │   ├── logger/               # Async batch writer & stats aggregation
│   │   └── api/                  # Control Plane REST API, sessions, SSE
│   ├── go.mod
│   └── Dockerfile
└── frontend/
    ├── src/
    │   ├── api/                  # Typed fetch client & SSE hook
    │   ├── components/
    │   └── pages/                # Login, Overview, Routes, API Keys, Live Logs
    ├── package.json
    └── vite.config.ts
```

---

## 10. Local Setup & Verification

### Prerequisites

* Docker & Docker Compose
* `make`
* Go (for backend development)
* Node.js 22.12+ and npm or pnpm (for frontend development)
* `vegeta` (load testing)

### Run Locally

```bash
git clone https://github.com/<your-username>/gatewayx.git
cd gatewayx
cp .env.example .env
docker compose up --build -d
make migrate-up
```

For local testing, give the mock upstream a fixed address in `docker-compose.yml` and allow only that address, for example `UPSTREAM_ALLOW_CIDRS=172.28.0.10/32`. Don't allow the whole Docker subnet, or routes could reach Redis and PostgreSQL. Set the shield's per-IP burst limit above the test rate.

### Verify Rate Limiting, Caching & Tenant Isolation

1. Sign up as **User A** (slug `aman`). Register a `/test` route pointing to the mock upstream with `60 req/min` and `cache_ttl_sec: 30`, then copy the key.
2. Run a burst test:

   ```bash
   echo "GET http://localhost:8080/aman/test" | vegeta attack -header "X-API-Key: gwx_live_..." -rate=100 -duration=10s | vegeta report
   ```

3. Expect about 60 `200` responses (the first `X-Cache: MISS`, later ones mostly `HIT`) and about 940 `429` responses.
4. Run the same test while calling a **User B** route. User B should keep receiving `200` with similar latency, within its own limit.
5. Also test: revoked key returns `401`; private-IP target is refused; a stopped Redis still rejects invalid keys.

---

## 11. Development Steps

Build in this order and don't start a step until the previous check passes. Times assume one part-time developer who knows Go and React.

| Step | When | Build | Done when |
| :--- | :--- | :--- | :--- |
| 1. Setup | Week 1 | Repo, Docker Compose, PostgreSQL, Redis, mock upstream, migrations, Makefile | `make migrate-up` works |
| 2. Basic proxy | Week 1 | `ReverseProxy` with `Rewrite`, timeouts, body cap, recovery, SSRF-safe dialer | Requests reach the mock; private targets are refused |
| 3. Accounts and routes | Week 2 | Signup, login, sessions, route CRUD, path matching | Each user sees and uses only their own routes |
| 4. API keys | Week 3 | Create, hash, verify, revoke, header stripping, Redis caching | Invalid and revoked keys get `401` |
| 5. Rate limiting | Week 3 | Lua script, `429` headers, fallback limiter | Limit holds under concurrent load |
| 6. Logging and stats | Week 4 | Async writer, counters, retention job | Traffic never blocks on the database |
| 7. Dashboard | Weeks 5–6 | Route and key pages, charts, SSE live feed | Setup to live traffic works in the browser |
| 8. Response cache | Week 7 | Cache rules, `ETag`, `singleflight` | No private response is ever cached |
| 9. Resilience | Week 8 | Bulkheads, circuit breaker | A dead upstream doesn't affect other routes |
| 10. Shield | Week 9 | Connection limits, IP bans, L1 blocklist | Floods are rejected early |
| 11. Hardening | Weeks 10–11 | Load, failure and security tests, TLS, documentation | Section 10 checks pass and latency is measured |

Write tests during every step, especially for auth, rate limiting and caching.