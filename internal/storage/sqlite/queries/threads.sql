-- name: ThreadCreate :one
INSERT INTO threads (account_id, gmail_thread_id)
VALUES (@account_id, @gmail_thread_id)
RETURNING id;

-- name: ThreadGetByGmailID :one
SELECT id, account_id, gmail_thread_id
FROM threads
WHERE account_id = @account_id
  AND gmail_thread_id = @gmail_thread_id;

-- name: ThreadGetByID :one
SELECT id, account_id, gmail_thread_id
FROM threads
WHERE id = @id;

-- name: ThreadDeleteEmpty :exec
DELETE FROM threads
WHERE id IN (sqlc.slice('ids'))
  AND NOT EXISTS (SELECT 1 FROM messages m WHERE m.thread_id = threads.id);
