// Package ratelimit implements the sliding-window limiter: a Redis Lua script
// (spec section 5) with a per-instance in-memory fallback when Redis fails.
package ratelimit

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const Window = time.Minute

// Script is the spec section 5 sliding-window log script.
const script = `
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
`

type Result struct {
	Allowed    bool
	Limit      int
	Remaining  int
	RetryAfter time.Duration
	Fallback   bool // decided by the in-memory limiter
}

type Limiter struct {
	rdb     *redis.Client
	script  *redis.Script
	timeout time.Duration
	mem     *memLimiter
	// skipUntil (unix nanos): after a Redis failure go straight to the fallback briefly,
	// so an outage doesn't add the Redis timeout to every request.
	skipUntil atomic.Int64
}

func New(rdb *redis.Client, redisTimeout time.Duration) *Limiter {
	return &Limiter{rdb: rdb, script: redis.NewScript(script), timeout: redisTimeout, mem: newMem()}
}

const redisBackoff = 500 * time.Millisecond

// Allow records one request for (routeID, keyHash) against limit per minute.
func (l *Limiter) Allow(ctx context.Context, routeID, keyHash string, limit int) Result {
	rk := "ratelimit:" + routeID + ":" + keyHash
	if time.Now().UnixNano() >= l.skipUntil.Load() {
		rctx, cancel := context.WithTimeout(ctx, l.timeout)
		v, err := l.script.Run(rctx, l.rdb, []string{rk}, limit, Window.Milliseconds(), uuid.NewString()).Int64Slice()
		cancel()
		if err == nil && len(v) == 3 {
			return Result{Allowed: v[0] == 1, Limit: limit, Remaining: int(v[1]), RetryAfter: time.Duration(v[2]) * time.Millisecond}
		}
		if ctx.Err() != nil {
			// The caller went away; that says nothing about Redis. Don't switch everyone to the fallback.
			return Result{Allowed: false, Limit: limit}
		}
		l.skipUntil.Store(time.Now().Add(redisBackoff).UnixNano())
	}
	r := l.mem.allow(rk, limit, time.Now())
	r.Fallback = true
	return r
}

// memLimiter is a per-instance sliding-window log.
type memLimiter struct {
	mu        sync.Mutex
	m         map[string][]time.Time
	lastSweep time.Time
}

func newMem() *memLimiter { return &memLimiter{m: map[string][]time.Time{}} }

func (m *memLimiter) allow(k string, limit int, now time.Time) Result {
	m.mu.Lock()
	defer m.mu.Unlock()
	cut := now.Add(-Window)
	if now.Sub(m.lastSweep) > Window {
		for key, ts := range m.m {
			if len(ts) == 0 || !ts[len(ts)-1].After(cut) {
				delete(m.m, key)
			}
		}
		m.lastSweep = now
	}
	ts := m.m[k]
	i := 0
	for i < len(ts) && !ts[i].After(cut) {
		i++
	}
	ts = ts[i:]
	if len(ts) < limit {
		m.m[k] = append(ts, now)
		return Result{Allowed: true, Limit: limit, Remaining: limit - len(ts) - 1}
	}
	m.m[k] = ts
	return Result{Limit: limit, RetryAfter: ts[0].Add(Window).Sub(now)}
}
