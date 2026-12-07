-- name: AccountCreate :one
INSERT INTO accounts (email, imap_host, imap_port, imap_security, username, created_at, smtp_host, smtp_port, smtp_security)
VALUES (@email, @imap_host, @imap_port, @imap_security, @username, @created_at, @smtp_host, @smtp_port, @smtp_security)
RETURNING id;

-- name: AccountGetByID :one
SELECT id, email, imap_host, imap_port, imap_security, username, created_at, smtp_host, smtp_port, smtp_security, signature
FROM accounts
WHERE id = @id;

-- name: AccountList :many
SELECT id, email, imap_host, imap_port, imap_security, username, created_at, smtp_host, smtp_port, smtp_security, signature
FROM accounts
ORDER BY email;

-- name: AccountDelete :execrows
DELETE FROM accounts
WHERE id = @id;

-- name: AccountUpdateSignature :execrows
UPDATE accounts
SET signature = @signature
WHERE id = @id;
