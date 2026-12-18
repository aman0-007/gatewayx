CREATE TABLE routes (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    path_prefix         TEXT NOT NULL,      -- '/funds' is exposed as /aman/funds/*
    target_url          TEXT NOT NULL,      -- validated, see Security
    upstream_secret_enc BYTEA,              -- encrypted shared secret
    rate_limit_rpm      INT NOT NULL DEFAULT 60  CHECK (rate_limit_rpm > 0),
    cache_ttl_sec       INT NOT NULL DEFAULT 0   CHECK (cache_ttl_sec >= 0),
    max_concurrent      INT NOT NULL DEFAULT 200 CHECK (max_concurrent > 0),
    timeout_ms          INT NOT NULL DEFAULT 5000 CHECK (timeout_ms > 0),
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, path_prefix),
    UNIQUE (id, user_id)
);
