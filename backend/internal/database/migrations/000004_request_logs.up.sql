CREATE TABLE request_logs (
    id          BIGSERIAL PRIMARY KEY,
    user_id     UUID REFERENCES users(id) ON DELETE CASCADE,  -- NULL if unmatched
    route_id    UUID REFERENCES routes(id) ON DELETE SET NULL,
    api_key_id  UUID REFERENCES api_keys(id) ON DELETE SET NULL,
    request_id  TEXT NOT NULL,
    method      TEXT NOT NULL,
    path        TEXT NOT NULL,   -- query string is not logged
    status_code INT NOT NULL,
    latency_ms  INT NOT NULL,
    cache_hit   BOOLEAN NOT NULL DEFAULT FALSE,
    client_ip   INET,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX ON request_logs (route_id, created_at DESC);
CREATE INDEX ON request_logs (user_id, created_at DESC);
