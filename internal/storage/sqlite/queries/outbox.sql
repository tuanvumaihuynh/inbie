-- name: OutboxCreate :one
INSERT INTO outbox (account_id, sender, to_addresses, subject, recipients, raw, answers_message_rowid, send_at, error, failed)
VALUES (@account_id, @sender, @to_addresses, @subject, @recipients, @raw, @answers_message_rowid, @send_at, '', 0)
RETURNING id;

-- name: OutboxGetByID :one
SELECT id, account_id, sender, to_addresses, subject, recipients, raw, answers_message_rowid, send_at, sending_at, error, failed
FROM outbox
WHERE id = @id;

-- name: OutboxList :many
SELECT id, account_id, sender, to_addresses, subject, recipients, raw, answers_message_rowid, send_at, sending_at, error, failed
FROM outbox
ORDER BY send_at, id;

-- name: OutboxDeleteWaiting :execrows
DELETE FROM outbox
WHERE id = @id
  AND sending_at IS NULL;

-- name: OutboxDelete :exec
DELETE FROM outbox
WHERE id = @id;

-- name: OutboxGetNextSendAt :one
SELECT send_at
FROM outbox
WHERE account_id = @account_id
  AND sending_at IS NULL
  AND failed = 0
ORDER BY send_at
LIMIT 1;

-- name: OutboxClaimDue :one
UPDATE outbox
SET sending_at = @now
WHERE id = (
    SELECT o.id
    FROM outbox o
    WHERE o.account_id = @account_id
      AND o.sending_at IS NULL
      AND o.failed = 0
      AND o.send_at <= @now
    ORDER BY o.send_at, o.id
    LIMIT 1
)
RETURNING id, account_id, sender, to_addresses, subject, recipients, raw, answers_message_rowid, send_at, sending_at, error, failed;

-- name: OutboxUpdateAfterError :exec
UPDATE outbox
SET sending_at = NULL,
    error = @error,
    failed = @failed,
    send_at = @send_at
WHERE id = @id;

-- name: OutboxFailInterrupted :execrows
UPDATE outbox
SET sending_at = NULL,
    error = @error,
    failed = 1
WHERE sending_at IS NOT NULL;
