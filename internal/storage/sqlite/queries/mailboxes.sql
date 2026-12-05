-- name: MailboxCreate :one
INSERT INTO mailboxes (account_id, path, role, uid_validity, uid_next, highest_modseq, oldest_synced_uid, synced_at)
VALUES (@account_id, @path, @role, @uid_validity, @uid_next, @highest_modseq, @oldest_synced_uid, @synced_at)
RETURNING id;

-- name: MailboxListByAccount :many
SELECT id, account_id, path, role, uid_validity, uid_next, highest_modseq, oldest_synced_uid, synced_at
FROM mailboxes
WHERE account_id = @account_id
ORDER BY path;

-- name: MailboxUpdate :execrows
UPDATE mailboxes
SET role = @role,
    uid_validity = @uid_validity,
    uid_next = @uid_next,
    highest_modseq = @highest_modseq,
    oldest_synced_uid = @oldest_synced_uid,
    synced_at = @synced_at
WHERE id = @id;

-- name: MailboxDelete :execrows
DELETE FROM mailboxes
WHERE id = @id;

-- name: MailboxGetByID :one
SELECT id, account_id, path, role, uid_validity, uid_next, highest_modseq, oldest_synced_uid, synced_at
FROM mailboxes
WHERE id = @id;
