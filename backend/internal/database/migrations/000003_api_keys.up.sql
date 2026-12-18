CREATE TABLE api_keys (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID NOT NULL,
    route_id       UUID NOT NULL,
    name           TEXT NOT NULL,
    key_prefix     TEXT NOT NULL,
    key_hash       TEXT UNIQUE NOT NULL,
    rate_limit_rpm INT CHECK (rate_limit_rpm > 0), -- NULL = use route default
    is_revoked     BOOLEAN NOT NULL DEFAULT FALSE,
    last_used_at   TIMESTAMPTZ,                    -- updated in batches
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- a key can only belong to a route owned by the same user
    FOREIGN KEY (route_id, user_id) REFERENCES routes(id, user_id) ON DELETE CASCADE
);
