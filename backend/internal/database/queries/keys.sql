-- name: CreateAPIKey :one
INSERT INTO api_keys (user_id, route_id, name, key_prefix, key_hash, rate_limit_rpm)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListAPIKeysByRoute :many
SELECT * FROM api_keys WHERE route_id = $1 AND user_id = $2 ORDER BY created_at, id;

-- name: RevokeAPIKey :one
UPDATE api_keys SET is_revoked = TRUE WHERE id = $1 AND user_id = $2 RETURNING *;

-- name: GetAPIKeyByHash :one
SELECT * FROM api_keys WHERE key_hash = $1;

-- name: TouchAPIKeys :exec
UPDATE api_keys k SET last_used_at = t.ts
FROM (SELECT unnest(@ids::uuid[]) AS id, unnest(@times::timestamptz[]) AS ts) t
WHERE k.id = t.id AND (k.last_used_at IS NULL OR k.last_used_at < t.ts);
