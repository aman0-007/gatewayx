-- name: StatsOverview :one
SELECT COALESCE(SUM(s.requests), 0)::bigint AS total,
       COALESCE(SUM(s.requests) FILTER (WHERE s.status_code >= 500), 0)::bigint AS errors_5xx,
       COALESCE(SUM(s.requests) FILTER (WHERE s.status_code = 429), 0)::bigint AS limited_429,
       COALESCE(SUM(s.cache_hits), 0)::bigint AS cache_hits
FROM route_stats_minute s
JOIN routes r ON r.id = s.route_id
WHERE r.user_id = $1 AND s.bucket_start >= $2;

-- name: CountActiveRoutes :one
SELECT COUNT(*)::bigint FROM routes WHERE user_id = $1 AND is_active;

-- name: CountActiveKeys :one
SELECT COUNT(*)::bigint FROM api_keys WHERE user_id = $1 AND NOT is_revoked;

-- name: StatsTraffic :many
SELECT date_bin(sqlc.arg(step)::interval, s.bucket_start, TIMESTAMPTZ '2000-01-01 00:00:00+00')::timestamptz AS bucket,
       COALESCE(SUM(s.requests) FILTER (WHERE s.status_code BETWEEN 200 AND 299), 0)::bigint AS ok_2xx,
       COALESCE(SUM(s.requests) FILTER (WHERE s.status_code IN (401, 403)), 0)::bigint AS auth_4xx,
       COALESCE(SUM(s.requests) FILTER (WHERE s.status_code = 429), 0)::bigint AS limited_429,
       COALESCE(SUM(s.requests) FILTER (WHERE s.status_code >= 500), 0)::bigint AS err_5xx
FROM route_stats_minute s
JOIN routes r ON r.id = s.route_id
WHERE r.user_id = sqlc.arg(user_id) AND s.bucket_start >= sqlc.arg(since)
  AND (sqlc.narg(route_id)::uuid IS NULL OR s.route_id = sqlc.narg(route_id))
GROUP BY 1
ORDER BY 1;

-- name: StatsLatencyBuckets :many
SELECT r.id AS route_id, r.path_prefix, b.idx::int AS idx, SUM(b.v)::bigint AS n
FROM route_stats_minute s
JOIN routes r ON r.id = s.route_id
CROSS JOIN LATERAL unnest(s.latency_buckets) WITH ORDINALITY AS b(v, idx)
WHERE r.user_id = $1 AND s.bucket_start >= $2
GROUP BY r.id, r.path_prefix, b.idx
ORDER BY r.path_prefix, b.idx;

-- name: TopLimitedIPs :many
SELECT host(client_ip)::text AS ip, COUNT(*)::bigint AS count
FROM request_logs
WHERE user_id = $1 AND status_code = 429 AND created_at >= $2 AND client_ip IS NOT NULL
GROUP BY client_ip
ORDER BY count DESC, client_ip
LIMIT 10;

-- name: RecentLogs :many
SELECT l.created_at, l.method, l.path, l.status_code, l.latency_ms, l.cache_hit,
       COALESCE(host(l.client_ip), '')::text AS client_ip,
       COALESCE(r.path_prefix, '')::text AS path_prefix, l.request_id
FROM request_logs l
LEFT JOIN routes r ON r.id = l.route_id
WHERE l.user_id = $1
ORDER BY l.created_at DESC, l.id DESC
LIMIT $2;
