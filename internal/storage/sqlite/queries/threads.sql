-- name: ThreadCreate :one
INSERT INTO threads (account_id, gmail_thread_id)
VALUES (@account_id, @gmail_thread_id)
RETURNING id;

-- name: ThreadGetByGmailID :one
SELECT id, account_id, gmail_thread_id
FROM threads
WHERE account_id = @account_id
  AND gmail_thread_id = @gmail_thread_id;
