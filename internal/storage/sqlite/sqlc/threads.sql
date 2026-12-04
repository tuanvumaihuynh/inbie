-- name: ThreadCreate :exec
INSERT INTO threads (id, account_id, gmail_thread_id)
VALUES (@id, @account_id, @gmail_thread_id);

-- name: ThreadGetByGmailID :one
SELECT id, account_id, gmail_thread_id
FROM threads
WHERE account_id = @account_id
  AND gmail_thread_id = @gmail_thread_id;
