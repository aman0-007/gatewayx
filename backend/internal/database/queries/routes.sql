-- name: CreateRoute :one
INSERT INTO routes (user_id, path_prefix, target_url, upstream_secret_enc,
                    rate_limit_rpm, cache_ttl_sec, max_concurrent, timeout_ms, is_active)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: ListRoutesByUser :many
SELECT * FROM routes WHERE user_id = $1 ORDER BY created_at, id;

-- name: GetRouteByUser :one
SELECT * FROM routes WHERE id = $1 AND user_id = $2;

-- name: UpdateRoute :one
UPDATE routes
SET path_prefix = $3, target_url = $4, rate_limit_rpm = $5, cache_ttl_sec = $6,
    max_concurrent = $7, timeout_ms = $8, is_active = $9
WHERE id = $1 AND user_id = $2
RETURNING *;

-- name: DeleteRoute :execrows
DELETE FROM routes WHERE id = $1 AND user_id = $2;

-- name: ListActiveRoutesBySlug :many
SELECT r.* FROM routes r
JOIN users u ON u.id = r.user_id
WHERE u.workspace_slug = $1 AND r.is_active
ORDER BY r.path_prefix;
