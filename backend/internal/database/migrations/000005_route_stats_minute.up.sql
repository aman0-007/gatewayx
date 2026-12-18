CREATE TABLE route_stats_minute (
    route_id        UUID NOT NULL REFERENCES routes(id) ON DELETE CASCADE,
    bucket_start    TIMESTAMPTZ NOT NULL,
    status_code     INT NOT NULL,
    requests        BIGINT NOT NULL,
    cache_hits      BIGINT NOT NULL,
    latency_buckets BIGINT[] NOT NULL, -- histogram for p50/p95/p99
    PRIMARY KEY (route_id, bucket_start, status_code)
);
