-- name: AccountCreate :one
INSERT INTO accounts (email, imap_host, imap_port, imap_security, username, created_at)
VALUES (@email, @imap_host, @imap_port, @imap_security, @username, @created_at)
RETURNING id;

-- name: AccountGetByID :one
SELECT id, email, imap_host, imap_port, imap_security, username, created_at
FROM accounts
WHERE id = @id;

-- name: AccountList :many
SELECT id, email, imap_host, imap_port, imap_security, username, created_at
FROM accounts
ORDER BY email;

-- name: AccountDelete :execrows
DELETE FROM accounts
WHERE id = @id;
