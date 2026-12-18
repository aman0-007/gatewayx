// Package api is the control plane: auth, route management, docs.
package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"gatewayx/internal/database/db"
	"gatewayx/internal/httpx"
	"gatewayx/internal/keycache"
	"gatewayx/internal/logstream"
	"gatewayx/internal/middleware"
	"gatewayx/internal/routecache"
	"gatewayx/internal/secrets"
)

// BreakerStates reports a route's circuit breaker state.
type BreakerStates interface {
	State(routeID string) string
}

type Deps struct {
	Breakers       BreakerStates // nil reports every route as closed
	Pool           *pgxpool.Pool
	Redis          *redis.Client
	Box            *secrets.Box
	Routes         *routecache.Cache
	Keys           *keycache.Cache
	Log            *slog.Logger
	DepTimeout     time.Duration
	SessionTTL     time.Duration
	CookieSecure   bool
	AllowedOrigins []string
	OpenAPI        []byte
	// LookupIP resolves hostnames when validating target_url (tests override).
	LookupIP func(ctx context.Context, host string) ([]net.IP, error)
	// AllowCIDRs mirrors UPSTREAM_ALLOW_CIDRS for create-time target validation.
	AllowCIDRs []string
	Hub        *logstream.Hub // live log fan-out; nil disables /api/logs/stream
}

type Server struct {
	Deps
	q    *db.Queries
	sess *sessionStore
	thr  *authThrottle
}

const maxJSONBody = 1 << 20

func New(d Deps) http.Handler {
	s := &Server{Deps: d, q: db.New(d.Pool), thr: newAuthThrottle()}
	s.sess = &sessionStore{rdb: d.Redis, ttl: d.SessionTTL, timeout: d.DepTimeout, secure: d.CookieSecure}
	if s.LookupIP == nil {
		s.LookupIP = func(ctx context.Context, host string) ([]net.IP, error) {
			return net.DefaultResolver.LookupIP(ctx, "ip", host)
		}
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.Recover(d.Log), securityHeaders)
	r.Get("/healthz", s.healthz)
	r.Get("/docs", s.docsPage)
	r.Get("/docs/openapi.yaml", s.openapiSpec)
	r.Get("/docs/init.js", s.docsInitJS)

	r.Group(func(r chi.Router) {
		r.Use(s.originCheck)
		r.Route("/api/auth", func(r chi.Router) {
			r.Post("/signup", s.signup)
			r.Post("/login", s.login)
			r.Post("/logout", s.logout)
			r.With(s.requireSession).Get("/me", s.me)
		})
		r.Route("/api/routes", func(r chi.Router) {
			r.Use(s.requireSession)
			r.Get("/", s.listRoutes)
			r.Post("/", s.createRoute)
			r.Get("/{id}", s.getRoute)
			r.Patch("/{id}", s.updateRoute)
			r.Delete("/{id}", s.deleteRoute)
			r.Get("/{id}/keys", s.listKeys)
			r.Post("/{id}/keys", s.createKey)
		})
		r.With(s.requireSession).Delete("/api/keys/{id}", s.revokeKey)
		r.Route("/api/stats", func(r chi.Router) {
			r.Use(s.requireSession)
			r.Get("/overview", s.statsOverview)
			r.Get("/traffic", s.statsTraffic)
			r.Get("/latency", s.statsLatency)
			r.Get("/top-limited-ips", s.statsTopLimitedIPs)
		})
		r.Route("/api/logs", func(r chi.Router) {
			r.Use(s.requireSession)
			r.Get("/recent", s.recentLogs)
			r.Get("/stream", s.logStream)
		})
	})
	return r
}

// securityHeaders adds baseline browser hardening; API responses are never cached.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), s.DepTimeout)
	defer cancel()
	if err := s.Pool.Ping(ctx); err != nil {
		s.Log.Warn("healthz: postgres unavailable")
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	if err := s.Redis.Ping(ctx).Err(); err != nil {
		s.Log.Warn("healthz: redis unavailable")
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	_, _ = w.Write([]byte("ok"))
}

// originCheck is the CSRF defence for cookie auth: every state-changing
// request must carry an Origin that matches this host or an allowed origin.
func (s *Server) originCheck(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		o := r.Header.Get("Origin")
		if o == "" || !s.originAllowed(o, r.Host) {
			httpx.Error(w, http.StatusForbidden, "origin not allowed")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) originAllowed(origin, host string) bool {
	for _, a := range s.AllowedOrigins {
		if a == origin {
			return true
		}
	}
	u, err := url.Parse(origin)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host == host
}

type ctxKey struct{}

func (s *Server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, err := s.sess.get(r.Context(), r)
		if err == errNoSession {
			httpx.Error(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "service unavailable")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess)))
	})
}

func sessionFrom(r *http.Request) *session { return r.Context().Value(ctxKey{}).(*session) }

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

func chiParam(r *http.Request, k string) string { return chi.URLParam(r, k) }

type detached struct {
	context.Context
	cancel context.CancelFunc
}

func detach(r *http.Request) detached {
	c, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
	return detached{c, cancel}
}
