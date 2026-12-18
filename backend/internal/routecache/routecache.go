// Package routecache serves a workspace's active routes from Redis, falling
// back to PostgreSQL. Fills use SET NX; writes from the control plane
// overwrite the entry after the DB commit.
package routecache

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"gatewayx/internal/database/db"
)

const (
	TTL         = 60 * time.Second
	negativeTTL = 10 * time.Second
	dbTimeout   = 2 * time.Second
)

// Route is the cached/served form of a routes row.
type Route struct {
	ID            string `json:"id"`
	UserID        string `json:"user_id"`
	PathPrefix    string `json:"path_prefix"`
	TargetURL     string `json:"target_url"`
	SecretEnc     []byte `json:"secret_enc,omitempty"`
	RateLimitRPM  int32  `json:"rate_limit_rpm"`
	CacheTTLSec   int32  `json:"cache_ttl_sec"`
	MaxConcurrent int32  `json:"max_concurrent"`
	TimeoutMs     int32  `json:"timeout_ms"`
	IsActive      bool   `json:"is_active"`
}

func FromDB(r db.Route) Route {
	return Route{
		ID: uuid.UUID(r.ID.Bytes).String(), UserID: uuid.UUID(r.UserID.Bytes).String(),
		PathPrefix: r.PathPrefix, TargetURL: r.TargetUrl, SecretEnc: r.UpstreamSecretEnc,
		RateLimitRPM: r.RateLimitRpm, CacheTTLSec: r.CacheTtlSec, MaxConcurrent: r.MaxConcurrent,
		TimeoutMs: r.TimeoutMs, IsActive: r.IsActive,
	}
}

// Match returns the active route with the longest path prefix matching path
// (on a segment boundary) and the remaining path to forward (always starts with "/").
func Match(routes []Route, path string) (Route, string, bool) {
	var best Route
	found := false
	for _, r := range routes {
		if !r.IsActive {
			continue
		}
		if path == r.PathPrefix || strings.HasPrefix(path, r.PathPrefix+"/") {
			if !found || len(r.PathPrefix) > len(best.PathPrefix) {
				best, found = r, true
			}
		}
	}
	if !found {
		return Route{}, "", false
	}
	rest := strings.TrimPrefix(path, best.PathPrefix)
	if rest == "" {
		rest = "/"
	}
	return best, rest, true
}

type Cache struct {
	rdb     *redis.Client
	q       *db.Queries
	timeout time.Duration
}

func New(rdb *redis.Client, q *db.Queries, redisTimeout time.Duration) *Cache {
	return &Cache{rdb: rdb, q: q, timeout: redisTimeout}
}

func key(slug string) string { return "gw:routes:" + slug }

// Get returns the workspace's active routes: Redis first, PostgreSQL on a miss
// or Redis error. An error means PostgreSQL failed too (callers fail closed).
func (c *Cache) Get(ctx context.Context, slug string) ([]Route, error) {
	rctx, cancel := context.WithTimeout(ctx, c.timeout)
	b, err := c.rdb.Get(rctx, key(slug)).Bytes()
	cancel()
	if err == nil {
		var routes []Route
		if json.Unmarshal(b, &routes) == nil {
			return routes, nil
		}
	}
	dctx, dcancel := context.WithTimeout(ctx, dbTimeout) // a stalled PostgreSQL must not hang requests
	rows, err := c.q.ListActiveRoutesBySlug(dctx, slug)
	dcancel()
	if err != nil {
		return nil, err
	}
	routes := make([]Route, 0, len(rows))
	for _, r := range rows {
		routes = append(routes, FromDB(r))
	}
	ttl := TTL
	if len(routes) == 0 {
		ttl = negativeTTL
	}
	if b, err := json.Marshal(routes); err == nil {
		rctx, cancel := context.WithTimeout(ctx, c.timeout)
		_ = c.rdb.SetNX(rctx, key(slug), b, ttl).Err() // NX: never clobber a fresher control-plane write
		cancel()
	}
	return routes, nil
}

// Refresh re-reads the workspace's routes from PostgreSQL and overwrites the
// Redis entry. Call it after the DB transaction committed. Retries briefly;
// the TTL bounds staleness if Redis stays down.
func (c *Cache) Refresh(ctx context.Context, slug string) error {
	rows, err := c.q.ListActiveRoutesBySlug(ctx, slug)
	if err != nil {
		return err
	}
	routes := make([]Route, 0, len(rows))
	for _, r := range rows {
		routes = append(routes, FromDB(r))
	}
	b, err := json.Marshal(routes)
	if err != nil {
		return err
	}
	ttl := TTL
	if len(routes) == 0 {
		ttl = negativeTTL
	}
	var last error
	for i := 0; i < 3; i++ {
		rctx, cancel := context.WithTimeout(ctx, c.timeout)
		last = c.rdb.Set(rctx, key(slug), b, ttl).Err()
		cancel()
		if last == nil {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return errors.Join(errors.New("redis route cache update failed"), last)
}
