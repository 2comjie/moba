-- name: InsertAccount :execresult
INSERT INTO account (status, created_at_unix, last_login_at_unix)
VALUES (?, ?, ?);

-- name: InsertAccountWithUid :exec
INSERT INTO account (uid, status, created_at_unix, last_login_at_unix)
VALUES (?, ?, ?, ?);

-- name: GetAccount :one
SELECT uid, status, created_at_unix, last_login_at_unix
FROM account
WHERE uid = ?;

-- name: LockAccount :one
SELECT uid, status, created_at_unix, last_login_at_unix
FROM account
WHERE uid = ?
FOR UPDATE;

-- name: TouchAccountLogin :exec
UPDATE account
SET last_login_at_unix = ?
WHERE uid = ?;

-- name: InsertIdentity :exec
INSERT INTO account_identity (uid, login_type, open_id, sign_public_key, created_at_unix)
VALUES (?, ?, ?, ?, ?);

-- name: GetIdentityUid :one
SELECT uid
FROM account_identity
WHERE login_type = ? AND open_id = ? AND sign_public_key = ?;

-- name: ExistsIdentity :one
SELECT EXISTS(
    SELECT 1
    FROM account_identity
    WHERE uid = ? AND login_type = ? AND open_id = ? AND sign_public_key = ?
    FOR SHARE
);

-- name: InsertCredential :exec
INSERT INTO account_credential (
    id, uid, login_type, open_id, device_id, token_hash, sign_public_key, created_at_unix, expires_at_unix
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetCredentialUid :one
SELECT uid
FROM account_credential
WHERE id = ?;

-- name: LockCredential :one
SELECT id, uid, login_type, open_id, device_id, token_hash, sign_public_key, created_at_unix, expires_at_unix
FROM account_credential
WHERE id = ? AND uid = ?
FOR UPDATE;

-- name: ExtendCredential :exec
UPDATE account_credential
SET expires_at_unix = ?
WHERE id = ?;

-- name: DeleteExpiredCredentials :execresult
DELETE FROM account_credential
WHERE expires_at_unix < ?
LIMIT 1000;
