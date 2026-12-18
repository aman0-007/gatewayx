// Package keycache resolves API key hashes: Redis first, PostgreSQL on a miss
// or Redis error. Fills use SET NX; the control plane overwrites after commit.
package keycache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"gatewayx/internal/database/db"
)

const (
	TTL         = 60 * time.Second
	negativeTTL = 10 * time.Second
	dbTimeout   = 2 * time.Second
)

// Entry is the cached form of an api_keys row. Found=false is a negative entry.
type Entry struct {
	Found        bool   `json:"found"`
	ID           string `json:"id,omitempty"`
	UserID       string `json:"user_id,omitempty"`
	RouteID      string `json:"route_id,omitempty"`
	RateLimitRPM int32  `json:"rate_limit_rpm,omitempty"` // 0 = use the route default
	Revoked      bool   `json:"revoked,omitempty"`
}

// Hash returns the hex SHA-256 of a raw key. Raw keys are never stored or logged.
func Hash(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

func FromDB(k db.ApiKey) Entry {
	e := Entry{
		Found: true, ID: uuid.UUID(k.ID.Bytes).String(), UserID: uuid.UUID(k.UserID.Bytes).String(),
		RouteID: uuid.UUID(k.RouteID.Bytes).String(), Revoked: k.IsRevoked,
	}
	if k.RateLimitRpm.Valid {
		e.RateLimitRPM = k.RateLimitRpm.Int32
	}
	return e
}

type Cache struct {
	rdb     *redis.Client
	q       *db.Queries
	timeout time.Duration
}

func New(rdb *redis.Client, q *db.Queries, redisTimeout time.Duration) *Cache {
	return &Cache{rdb: rdb, q: q, timeout: redisTimeout}
}

func key(hash string) string { return "gw:key:" + hash }

// Get returns the entry for a key hash. An error means PostgreSQL failed too
// (and Redis had no answer): callers must fail closed.
func (c *Cache) Get(ctx context.Context, hash string) (Entry, error) {
	rctx, cancel := context.WithTimeout(ctx, c.timeout)
	b, err := c.rdb.Get(rctx, key(hash)).Bytes()
	cancel()
	if err == nil {
		var e Entry
		if json.Unmarshal(b, &e) == nil {
			return e, nil
		}
	}
	dctx, dcancel := context.WithTimeout(ctx, dbTimeout) // a stalled PostgreSQL must not hang requests
	row, err := c.q.GetAPIKeyByHash(dctx, hash)
	dcancel()
	var e Entry
	ttl := TTL
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		e, ttl = Entry{}, negativeTTL
	case err != nil:
		return Entry{}, err
	default:
		e = FromDB(row)
	}
	if b, err := json.Marshal(e); err == nil {
		rctx, cancel := context.WithTimeout(ctx, c.timeout)
		_ = c.rdb.SetNX(rctx, key(hash), b, ttl).Err() // NX: never clobber a fresher control-plane write
		cancel()
	}
	return e, nil
}

// Put overwrites the Redis entry (call after the DB commit). Retries briefly;
// the TTL bounds staleness if Redis stays down.
func (c *Cache) Put(ctx context.Context, hash string, e Entry) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	var last error
	for i := 0; i < 3; i++ {
		rctx, cancel := context.WithTimeout(ctx, time.Second)
		last = c.rdb.Set(rctx, key(hash), b, TTL).Err()
		cancel()
		if last == nil {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return errors.Join(errors.New("redis key cache update failed"), last)
}
