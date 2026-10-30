-- name: CreateUser :one
INSERT INTO users (email, password_hash) VALUES ($1, $2)
RETURNING *;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = $1;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: GetOAuthUser :one
SELECT u.* FROM users u
JOIN oauth_identities o ON o.user_id = u.id
WHERE o.provider = $1 AND o.subject = $2;

-- name: CreateOAuthIdentity :exec
INSERT INTO oauth_identities (provider, subject, user_id) VALUES ($1, $2, $3);
