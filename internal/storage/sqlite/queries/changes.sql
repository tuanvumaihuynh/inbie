-- name: PendingChangeGetByMessageAndKind :one
SELECT id, account_id, message_rowid, kind, value, from_mailbox_id, from_uid, to_mailbox_id, version
FROM pending_changes
WHERE message_rowid = @message_rowid
  AND kind = @kind;

-- name: PendingChangeGetByID :one
SELECT id, account_id, message_rowid, kind, value, from_mailbox_id, from_uid, to_mailbox_id, version
FROM pending_changes
WHERE id = @id;

-- name: PendingChangeCreate :one
INSERT INTO pending_changes (account_id, message_rowid, kind, value, from_mailbox_id, from_uid, to_mailbox_id, version)
VALUES (@account_id, @message_rowid, @kind, @value, @from_mailbox_id, @from_uid, @to_mailbox_id, 1)
RETURNING id;

-- name: PendingChangeUpdate :exec
UPDATE pending_changes
SET value = @value,
    from_mailbox_id = @from_mailbox_id,
    from_uid = @from_uid,
    to_mailbox_id = @to_mailbox_id,
    version = version + 1
WHERE id = @id;

-- name: PendingChangeListByAccount :many
SELECT id, account_id, message_rowid, kind, value, from_mailbox_id, from_uid, to_mailbox_id, version
FROM pending_changes
WHERE account_id = @account_id
ORDER BY id;

-- name: PendingChangeDelete :exec
DELETE FROM pending_changes
WHERE id = @id;

-- name: PendingChangeListKindsByMessage :many
SELECT kind
FROM pending_changes
WHERE message_rowid = @message_rowid;

-- name: PendingChangeListFromUIDsByMailbox :many
SELECT from_uid
FROM pending_changes
WHERE from_mailbox_id = @from_mailbox_id
  AND kind = 'move'
  AND to_mailbox_id != from_mailbox_id;

-- name: PendingChangeGetLabel :one
SELECT id, account_id, message_rowid, kind, value, from_mailbox_id, from_uid, to_mailbox_id, version
FROM pending_changes
WHERE message_rowid = @message_rowid
  AND kind = 'label'
  AND to_mailbox_id = @to_mailbox_id;

-- name: PendingChangeListLabelsByMessage :many
SELECT to_mailbox_id
FROM pending_changes
WHERE message_rowid = @message_rowid
  AND kind = 'label';
