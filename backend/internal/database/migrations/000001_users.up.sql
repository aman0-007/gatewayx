CREATE TABLE users (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email          TEXT UNIQUE NOT NULL,
    workspace_slug TEXT UNIQUE NOT NULL, -- reserved words (api, admin, login) rejected
    password_hash  TEXT NOT NULL,        -- argon2id
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
