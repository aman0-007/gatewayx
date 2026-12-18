package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"gatewayx/internal/database/db"
	"gatewayx/internal/httpx"
	"gatewayx/internal/middleware"
	"gatewayx/internal/secrets"
	"gatewayx/internal/ssrf"
)

var prefixRe = regexp.MustCompile(`^/[A-Za-z0-9._~-]+(?:/[A-Za-z0-9._~-]+)*$`)

func reqID(r *http.Request) string { return middleware.GetRequestID(r.Context()) }

type routeResp struct {
	ID             string    `json:"id"`
	PathPrefix     string    `json:"path_prefix"`
	TargetURL      string    `json:"target_url"`
	RateLimitRPM   int32     `json:"rate_limit_rpm"`
	CacheTTLSec    int32     `json:"cache_ttl_sec"`
	MaxConcurrent  int32     `json:"max_concurrent"`
	TimeoutMs      int32     `json:"timeout_ms"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
	BreakerState   string    `json:"breaker_state"`             // closed, open or half-open
	UpstreamSecret string    `json:"upstream_secret,omitempty"` // only on create
}

func (s *Server) toRouteResp(r db.Route) routeResp {
	id := uuid.UUID(r.ID.Bytes).String()
	state := "closed"
	if s.Breakers != nil {
		state = s.Breakers.State(id)
	}
	return routeResp{
		BreakerState: state,
		ID:           id, PathPrefix: r.PathPrefix, TargetURL: r.TargetUrl,
		RateLimitRPM: r.RateLimitRpm, CacheTTLSec: r.CacheTtlSec, MaxConcurrent: r.MaxConcurrent,
		TimeoutMs: r.TimeoutMs, IsActive: r.IsActive, CreatedAt: r.CreatedAt.Time,
	}
}

type routeIn struct {
	PathPrefix    *string `json:"path_prefix"`
	TargetURL     *string `json:"target_url"`
	RateLimitRPM  *int32  `json:"rate_limit_rpm"`
	CacheTTLSec   *int32  `json:"cache_ttl_sec"`
	MaxConcurrent *int32  `json:"max_concurrent"`
	TimeoutMs     *int32  `json:"timeout_ms"`
	IsActive      *bool   `json:"is_active"`
}

func (s *Server) validateRoute(ctx context.Context, p db.CreateRouteParams) error {
	if len(p.PathPrefix) > 100 || !prefixRe.MatchString(p.PathPrefix) {
		return errors.New("path_prefix must look like /funds (letters, digits, . _ ~ -), up to 100 chars")
	}
	for _, seg := range strings.Split(p.PathPrefix, "/") {
		if seg == "." || seg == ".." {
			return errors.New("path_prefix must not contain . or .. segments")
		}
	}
	if len(p.TargetUrl) > 2048 {
		return errors.New("target_url is too long")
	}
	u, err := ssrf.ValidateTargetURL(p.TargetUrl)
	if err != nil {
		return err
	}
	if err := s.checkHost(ctx, u.Hostname()); err != nil {
		return err
	}
	switch {
	case p.RateLimitRpm < 1 || p.RateLimitRpm > 1_000_000:
		return errors.New("rate_limit_rpm must be 1-1000000")
	case p.CacheTtlSec < 0 || p.CacheTtlSec > 86400:
		return errors.New("cache_ttl_sec must be 0-86400")
	case p.MaxConcurrent < 1 || p.MaxConcurrent > 10000:
		return errors.New("max_concurrent must be 1-10000")
	case p.TimeoutMs < 1 || p.TimeoutMs > 30000:
		return errors.New("timeout_ms must be 1-30000")
	}
	return nil
}

var errBlockedTarget = errors.New("target_url points to an address that is not allowed")

// checkHost is a friendly early check. The real enforcement is the dialer,
// which re-checks the resolved IP on every connection.
func (s *Server) checkHost(ctx context.Context, host string) error {
	allow := s.allowPrefixes()
	if ip, err := netip.ParseAddr(host); err == nil {
		if !ssrf.IPAllowed(ip, allow) {
			return errBlockedTarget
		}
		return nil
	}
	lctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	ips, err := s.LookupIP(lctx, host)
	if err != nil {
		return nil // unresolvable now; the dialer still checks at request time
	}
	for _, ip := range ips {
		if a, ok := netip.AddrFromSlice(net.IP(ip)); ok && !ssrf.IPAllowed(a, allow) {
			return errBlockedTarget
		}
	}
	return nil
}

func (s *Server) allowPrefixes() []netip.Prefix {
	var out []netip.Prefix
	for _, c := range s.AllowCIDRs {
		if p, err := netip.ParsePrefix(c); err == nil {
			out = append(out, p)
		}
	}
	return out
}

func (s *Server) refreshCache(r *http.Request, slug string) {
	// Detached from the request so a client disconnect doesn't skip the update.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
	defer cancel()
	if err := s.Routes.Refresh(ctx, slug); err != nil {
		s.Log.Warn("route cache refresh failed; TTL will bound staleness", "request_id", reqID(r))
	}
}

func (s *Server) listRoutes(w http.ResponseWriter, r *http.Request) {
	rows, err := s.q.ListRoutesByUser(r.Context(), userUUID(sessionFrom(r)))
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	out := make([]routeResp, 0, len(rows))
	for _, x := range rows {
		out = append(out, s.toRouteResp(x))
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (s *Server) createRoute(w http.ResponseWriter, r *http.Request) {
	var in routeIn
	if !decode(w, r, &in) {
		return
	}
	if in.PathPrefix == nil || in.TargetURL == nil {
		httpx.Error(w, http.StatusBadRequest, "path_prefix and target_url are required")
		return
	}
	p := db.CreateRouteParams{
		UserID: userUUID(sessionFrom(r)), PathPrefix: *in.PathPrefix, TargetUrl: strings.TrimRight(*in.TargetURL, "/"),
		RateLimitRpm: def(in.RateLimitRPM, 60), CacheTtlSec: def(in.CacheTTLSec, 0),
		MaxConcurrent: def(in.MaxConcurrent, 200), TimeoutMs: def(in.TimeoutMs, 5000), IsActive: true,
	}
	if in.IsActive != nil {
		p.IsActive = *in.IsActive
	}
	if err := s.validateRoute(r.Context(), p); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	secret, err := secrets.NewSecret()
	if err == nil {
		p.UpstreamSecretEnc, err = s.Box.Seal([]byte(secret))
	}
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	row, err := s.q.CreateRoute(r.Context(), p)
	if err != nil {
		s.dbError(w, r, err)
		return
	}
	s.refreshCache(r, sessionFrom(r).Slug)
	resp := s.toRouteResp(row)
	resp.UpstreamSecret = secret // shown once; only the encrypted form is stored
	httpx.JSON(w, http.StatusCreated, resp)
}

func (s *Server) getRoute(w http.ResponseWriter, r *http.Request) {
	row, ok := s.ownedRoute(w, r)
	if !ok {
		return
	}
	httpx.JSON(w, http.StatusOK, s.toRouteResp(row))
}

func (s *Server) updateRoute(w http.ResponseWriter, r *http.Request) {
	cur, ok := s.ownedRoute(w, r)
	if !ok {
		return
	}
	var in routeIn
	if !decode(w, r, &in) {
		return
	}
	p := db.CreateRouteParams{
		PathPrefix: pick(in.PathPrefix, cur.PathPrefix), TargetUrl: strings.TrimRight(pick(in.TargetURL, cur.TargetUrl), "/"),
		RateLimitRpm: def(in.RateLimitRPM, cur.RateLimitRpm), CacheTtlSec: def(in.CacheTTLSec, cur.CacheTtlSec),
		MaxConcurrent: def(in.MaxConcurrent, cur.MaxConcurrent), TimeoutMs: def(in.TimeoutMs, cur.TimeoutMs),
		IsActive: cur.IsActive,
	}
	if in.IsActive != nil {
		p.IsActive = *in.IsActive
	}
	if err := s.validateRoute(r.Context(), p); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	row, err := s.q.UpdateRoute(r.Context(), db.UpdateRouteParams{
		ID: cur.ID, UserID: cur.UserID, PathPrefix: p.PathPrefix, TargetUrl: p.TargetUrl,
		RateLimitRpm: p.RateLimitRpm, CacheTtlSec: p.CacheTtlSec, MaxConcurrent: p.MaxConcurrent,
		TimeoutMs: p.TimeoutMs, IsActive: p.IsActive,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "route not found")
		return
	}
	if err != nil {
		s.dbError(w, r, err)
		return
	}
	s.refreshCache(r, sessionFrom(r).Slug)
	httpx.JSON(w, http.StatusOK, s.toRouteResp(row))
}

func (s *Server) deleteRoute(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	n, err := s.q.DeleteRoute(r.Context(), db.DeleteRouteParams{ID: id, UserID: userUUID(sessionFrom(r))})
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	if n == 0 {
		httpx.Error(w, http.StatusNotFound, "route not found")
		return
	}
	s.refreshCache(r, sessionFrom(r).Slug)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) ownedRoute(w http.ResponseWriter, r *http.Request) (db.Route, bool) {
	id, ok := parseID(w, r)
	if !ok {
		return db.Route{}, false
	}
	row, err := s.q.GetRouteByUser(r.Context(), db.GetRouteByUserParams{ID: id, UserID: userUUID(sessionFrom(r))})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "route not found") // same answer for "not yours" and "missing"
		return db.Route{}, false
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return db.Route{}, false
	}
	return row, true
}

func parseID(w http.ResponseWriter, r *http.Request) (pgtype.UUID, bool) {
	id, err := uuid.Parse(chiParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "route not found")
		return pgtype.UUID{}, false
	}
	return pgtype.UUID{Bytes: id, Valid: true}, true
}

func (s *Server) dbError(w http.ResponseWriter, r *http.Request, err error) {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		httpx.Error(w, http.StatusConflict, "a route with this path_prefix already exists")
		return
	}
	s.Log.Error("database error", "request_id", reqID(r), "err_class", errClass(err))
	httpx.Error(w, http.StatusServiceUnavailable, "service unavailable")
}

// errClass names an error without leaking values: the PostgreSQL error code
// when there is one, otherwise the Go type.
func errClass(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return "pg:" + pe.Code
	}
	return fmt.Sprintf("%T", err)
}

func def(v *int32, d int32) int32 {
	if v != nil {
		return *v
	}
	return d
}

func pick(v *string, d string) string {
	if v != nil {
		return *v
	}
	return d
}
