package proxy

import (
	"context"
	"math"
	"net/http"
	"strconv"

	"gatewayx/internal/httpx"
	"gatewayx/internal/keycache"
	"gatewayx/internal/logger"
	"gatewayx/internal/middleware"
	"gatewayx/internal/ratelimit"
	"gatewayx/internal/routecache"
	"gatewayx/internal/shield"
)

// KeySource resolves a key hash (Redis, then PostgreSQL).
type KeySource interface {
	Get(ctx context.Context, hash string) (keycache.Entry, error)
}

// Limiter is the sliding-window rate limiter.
type Limiter interface {
	Allow(ctx context.Context, routeID, keyHash string, limit int) ratelimit.Result
}

// authorize checks the API key and the rate limit for a matched route. It
// writes the response and returns false when the request must not proceed.
func (h *Handler) authorize(w http.ResponseWriter, r *http.Request, route routecache.Route, meta *logger.Meta) bool {
	meta.UserID, meta.RouteID, meta.PathPrefix = route.UserID, route.ID, route.PathPrefix
	raw := r.Header.Get("X-API-Key")
	if raw == "" {
		h.authFailed(r)
		httpx.Error(w, http.StatusUnauthorized, "invalid or missing API key")
		return false
	}
	hash := keycache.Hash(raw)
	// A key that was rate limited stays blocked in memory until its
	// Retry-After time, without asking Redis again.
	if wait, blocked := h.opts.Shield.KeyBlocked(route.ID, hash); blocked {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("Retry-After", shield.RetrySecs(wait))
		httpx.Error(w, http.StatusTooManyRequests, "rate limit exceeded")
		return false
	}
	e, err := h.opts.Keys.Get(r.Context(), hash)
	if err != nil {
		// Redis had no answer and PostgreSQL failed: fail closed.
		h.opts.Log.Error("key lookup failed", "request_id", middleware.GetRequestID(r.Context()))
		httpx.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return false
	}
	if !e.Found || e.Revoked {
		h.authFailed(r)
		httpx.Error(w, http.StatusUnauthorized, "invalid or missing API key")
		return false
	}
	meta.APIKeyID = e.ID
	if e.RouteID != route.ID {
		httpx.Error(w, http.StatusForbidden, "API key is not valid for this route")
		return false
	}
	limit := int(route.RateLimitRPM)
	if e.RateLimitRPM > 0 {
		limit = int(e.RateLimitRPM)
	}
	res := h.opts.Limiter.Allow(r.Context(), route.ID, hash, limit)
	w.Header().Set("X-RateLimit-Limit", strconv.Itoa(res.Limit))
	w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(res.Remaining))
	if !res.Allowed {
		secs := int(math.Ceil(res.RetryAfter.Seconds()))
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		h.opts.Shield.BlockKey(route.ID, hash, res.RetryAfter)
		httpx.Error(w, http.StatusTooManyRequests, "rate limit exceeded")
		return false
	}
	return true
}

// authFailed feeds the per-IP failed-auth limit.
func (h *Handler) authFailed(r *http.Request) {
	if ip, ok := shield.IPFrom(r.Context()); ok {
		h.opts.Shield.AuthFailed(ip)
	}
}
