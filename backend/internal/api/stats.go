package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"errors"

	"gatewayx/internal/database/db"
	"gatewayx/internal/httpx"
	"gatewayx/internal/logger"
	"gatewayx/internal/stats"
)

type statsRange struct {
	name  string
	span  time.Duration
	step  time.Duration
	since time.Time
}

func parseRange(w http.ResponseWriter, r *http.Request) (statsRange, bool) {
	var sr statsRange
	switch v := r.URL.Query().Get("range"); v {
	case "", "1h":
		sr = statsRange{name: "1h", span: time.Hour, step: time.Minute}
	case "24h":
		sr = statsRange{name: "24h", span: 24 * time.Hour, step: 15 * time.Minute}
	case "7d":
		sr = statsRange{name: "7d", span: 7 * 24 * time.Hour, step: time.Hour}
	default:
		httpx.Error(w, http.StatusBadRequest, "range must be 1h, 24h or 7d")
		return sr, false
	}
	sr.since = time.Now().Add(-sr.span).Truncate(time.Minute)
	return sr, true
}

func tstz(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func unavailable(w http.ResponseWriter) {
	httpx.Error(w, http.StatusServiceUnavailable, "service unavailable")
}

type overviewResp struct {
	Range         string  `json:"range"`
	TotalRequests int64   `json:"total_requests"`
	ErrorRate     float64 `json:"error_rate"`
	CacheHitRatio float64 `json:"cache_hit_ratio"`
	Limited429    int64   `json:"limited_429"`
	ActiveRoutes  int64   `json:"active_routes"`
	ActiveKeys    int64   `json:"active_keys"`
}

func (s *Server) statsOverview(w http.ResponseWriter, r *http.Request) {
	sr, ok := parseRange(w, r)
	if !ok {
		return
	}
	uid := userUUID(sessionFrom(r))
	o, err := s.q.StatsOverview(r.Context(), db.StatsOverviewParams{UserID: uid, BucketStart: tstz(sr.since)})
	if err != nil {
		unavailable(w)
		return
	}
	routes, err1 := s.q.CountActiveRoutes(r.Context(), uid)
	keys, err2 := s.q.CountActiveKeys(r.Context(), uid)
	if err1 != nil || err2 != nil {
		unavailable(w)
		return
	}
	out := overviewResp{Range: sr.name, TotalRequests: o.Total, Limited429: o.Limited429, ActiveRoutes: routes, ActiveKeys: keys}
	if o.Total > 0 {
		out.ErrorRate = float64(o.Errors5xx) / float64(o.Total)
		out.CacheHitRatio = float64(o.CacheHits) / float64(o.Total)
	}
	httpx.JSON(w, http.StatusOK, out)
}

type trafficPoint struct {
	Time       time.Time `json:"time"`
	Ok2xx      int64     `json:"ok_2xx"`
	Auth4xx    int64     `json:"auth_401_403"`
	Limited429 int64     `json:"limited_429"`
	Err5xx     int64     `json:"err_5xx"`
}

func (s *Server) statsTraffic(w http.ResponseWriter, r *http.Request) {
	sr, ok := parseRange(w, r)
	if !ok {
		return
	}
	uid := userUUID(sessionFrom(r))
	var rid pgtype.UUID
	if v := r.URL.Query().Get("route_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			httpx.Error(w, http.StatusNotFound, "route not found")
			return
		}
		rid = pgtype.UUID{Bytes: id, Valid: true}
		if _, err := s.q.GetRouteByUser(r.Context(), db.GetRouteByUserParams{ID: rid, UserID: uid}); errors.Is(err, pgx.ErrNoRows) {
			httpx.Error(w, http.StatusNotFound, "route not found")
			return
		} else if err != nil {
			unavailable(w)
			return
		}
	}
	rows, err := s.q.StatsTraffic(r.Context(), db.StatsTrafficParams{
		Step: pgtype.Interval{Microseconds: sr.step.Microseconds(), Valid: true}, UserID: uid, Since: tstz(sr.since), RouteID: rid,
	})
	if err != nil {
		unavailable(w)
		return
	}
	pts := make([]trafficPoint, 0, len(rows))
	for _, x := range rows {
		pts = append(pts, trafficPoint{x.Bucket.Time, x.Ok2xx, x.Auth4xx, x.Limited429, x.Err5xx})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"range": sr.name, "step_seconds": int(sr.step.Seconds()), "points": pts})
}

type latencyRoute struct {
	RouteID    string  `json:"route_id"`
	PathPrefix string  `json:"path_prefix"`
	Requests   int64   `json:"requests"`
	P50Ms      float64 `json:"p50_ms"`
	P95Ms      float64 `json:"p95_ms"`
	P99Ms      float64 `json:"p99_ms"`
}

func (s *Server) statsLatency(w http.ResponseWriter, r *http.Request) {
	sr, ok := parseRange(w, r)
	if !ok {
		return
	}
	rows, err := s.q.StatsLatencyBuckets(r.Context(), db.StatsLatencyBucketsParams{UserID: userUUID(sessionFrom(r)), BucketStart: tstz(sr.since)})
	if err != nil {
		unavailable(w)
		return
	}
	out := []latencyRoute{}
	var counts []int64
	flush := func() {
		if len(out) == 0 {
			return
		}
		cur := &out[len(out)-1]
		for _, c := range counts {
			cur.Requests += c
		}
		b := logger.LatencyBoundsMs[:]
		cur.P50Ms, cur.P95Ms, cur.P99Ms = round1(stats.Percentile(counts, b, 0.5)), round1(stats.Percentile(counts, b, 0.95)), round1(stats.Percentile(counts, b, 0.99))
	}
	last := ""
	for _, x := range rows {
		id := uuid.UUID(x.RouteID.Bytes).String()
		if id != last {
			flush()
			out = append(out, latencyRoute{RouteID: id, PathPrefix: x.PathPrefix})
			counts = make([]int64, logger.NumBuckets)
			last = id
		}
		if i := int(x.Idx) - 1; i >= 0 && i < len(counts) {
			counts[i] += x.N
		}
	}
	flush()
	httpx.JSON(w, http.StatusOK, map[string]any{"range": sr.name, "estimated": true, "routes": out})
}

func round1(f float64) float64 { return float64(int64(f*10+0.5)) / 10 }

func (s *Server) statsTopLimitedIPs(w http.ResponseWriter, r *http.Request) {
	sr, ok := parseRange(w, r)
	if !ok {
		return
	}
	rows, err := s.q.TopLimitedIPs(r.Context(), db.TopLimitedIPsParams{UserID: userUUID(sessionFrom(r)), CreatedAt: tstz(sr.since)})
	if err != nil {
		unavailable(w)
		return
	}
	type ipCount struct {
		IP    string `json:"ip"`
		Count int64  `json:"count"`
	}
	ips := make([]ipCount, 0, len(rows))
	for _, x := range rows {
		ips = append(ips, ipCount{x.Ip, x.Count})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"range": sr.name, "ips": ips})
}

func (s *Server) recentLogs(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			httpx.Error(w, http.StatusBadRequest, "limit must be 1-200")
			return
		}
		limit = n
	}
	rows, err := s.q.RecentLogs(r.Context(), db.RecentLogsParams{UserID: userUUID(sessionFrom(r)), Limit: int32(limit)})
	if err != nil {
		unavailable(w)
		return
	}
	type logRow struct {
		Time       time.Time `json:"time"`
		Method     string    `json:"method"`
		Path       string    `json:"path"`
		Status     int32     `json:"status"`
		LatencyMs  int32     `json:"latency_ms"`
		CacheHit   bool      `json:"cache_hit"`
		ClientIP   string    `json:"client_ip"`
		PathPrefix string    `json:"path_prefix"`
		RequestID  string    `json:"request_id"`
	}
	out := make([]logRow, 0, len(rows))
	for _, x := range rows {
		out = append(out, logRow{x.CreatedAt.Time, x.Method, x.Path, x.StatusCode, x.LatencyMs, x.CacheHit, x.ClientIp, x.PathPrefix, x.RequestID})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"logs": out})
}
