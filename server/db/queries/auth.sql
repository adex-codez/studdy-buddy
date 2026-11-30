-- name: CreateUser :one
INSERT INTO users (email, display_name, password_hash, email_verified)
VALUES (
    sqlc.arg('email'),
    sqlc.arg('display_name'),
    NULLIF(sqlc.arg('password_hash')::text, ''),
    sqlc.arg('email_verified')
)
RETURNING id, email, display_name, COALESCE(password_hash, '') AS password_hash, email_verified;

-- name: UserByEmail :one
SELECT id, email, display_name, COALESCE(password_hash, '') AS password_hash, email_verified
FROM users
WHERE email = sqlc.arg('email');

-- name: UserByID :one
SELECT id, email, display_name, COALESCE(password_hash, '') AS password_hash, email_verified
FROM users
WHERE id = sqlc.arg('id');

-- name: CreateSession :exec
INSERT INTO sessions (user_id, token_hash, expires_at)
VALUES (sqlc.arg('user_id'), sqlc.arg('token_hash'), sqlc.arg('expires_at'));

-- name: SessionByDigest :one
SELECT
    s.id AS session_id,
    s.expires_at AS session_expires_at,
    u.id AS user_id,
    u.email AS user_email,
    u.display_name AS user_display_name,
    COALESCE(u.password_hash, '') AS user_password_hash,
    u.email_verified AS user_email_verified
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.token_hash = sqlc.arg('token_hash')
  AND s.expires_at > now();

-- name: DeleteSession :exec
DELETE FROM sessions
WHERE token_hash = sqlc.arg('token_hash');

-- name: IdentityBySubject :one
SELECT id, user_id, provider, provider_user_id, email
FROM oauth_accounts
WHERE provider = sqlc.arg('provider')
  AND provider_user_id = sqlc.arg('provider_user_id');

-- name: CreateIdentity :exec
INSERT INTO oauth_accounts (user_id, provider, provider_user_id, email)
VALUES (
    sqlc.arg('user_id'),
    sqlc.arg('provider'),
    sqlc.arg('provider_user_id'),
    sqlc.arg('email')
);
