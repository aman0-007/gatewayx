-- name: InsertRequestLogs :copyfrom
INSERT INTO request_logs (user_id, route_id, api_key_id, request_id, method, path,
                          status_code, latency_ms, cache_hit, client_ip, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: UpsertRouteStat :exec
INSERT INTO route_stats_minute (route_id, bucket_start, status_code, requests, cache_hits, latency_buckets)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (route_id, bucket_start, status_code) DO UPDATE SET
  requests = route_stats_minute.requests + EXCLUDED.requests,
  cache_hits = route_stats_minute.cache_hits + EXCLUDED.cache_hits,
  latency_buckets = ARRAY(
    SELECT COALESCE(route_stats_minute.latency_buckets[i], 0) + COALESCE(EXCLUDED.latency_buckets[i], 0)
    FROM generate_series(1, GREATEST(cardinality(route_stats_minute.latency_buckets), cardinality(EXCLUDED.latency_buckets))) AS i
    ORDER BY i
  );

-- name: DeleteOldRequestLogs :execrows
DELETE FROM request_logs WHERE created_at < $1;
