-- name: MessageGetLastIDBetween :one
SELECT rowid
FROM messages
WHERE rowid >= @first_id
  AND rowid <= @last_id
ORDER BY rowid DESC
LIMIT 1;

-- name: MessageGetFreeIDBetween :one
SELECT CAST(m.rowid - 1 AS INTEGER) AS free_id
FROM messages m
WHERE m.rowid > @first_id
  AND m.rowid <= @last_id
  AND NOT EXISTS (SELECT 1 FROM messages p WHERE p.rowid = m.rowid - 1)
ORDER BY m.rowid DESC
LIMIT 1;

-- name: MessageCreate :exec
INSERT INTO messages (
    rowid, account_id, thread_id, gmail_message_id, message_id, in_reply_to, reference_ids,
    subject, from_text, to_text, sent_at, received_at, size, seen, flagged, has_attachments
) VALUES (
    @rowid, @account_id, @thread_id, @gmail_message_id, @message_id, @in_reply_to, @reference_ids,
    @subject, @from_text, @to_text, @sent_at, @received_at, @size, @seen, @flagged, @has_attachments
);

-- name: MessageGetByID :one
SELECT rowid, account_id, thread_id, gmail_message_id, message_id, in_reply_to, reference_ids,
       subject, from_text, to_text, sent_at, received_at, size, seen, flagged, has_attachments
FROM messages
WHERE rowid = @rowid;

-- name: MessageExists :one
SELECT EXISTS (SELECT 1 FROM messages WHERE rowid = @rowid) AS found;

-- name: MessageUpdateFlags :execrows
UPDATE messages
SET seen = @seen,
    flagged = @flagged
WHERE rowid = @rowid;

-- name: MessageDelete :execrows
DELETE FROM messages
WHERE rowid = @rowid;

-- name: MessageAddressCreate :exec
INSERT INTO message_addresses (message_rowid, kind, position, email, name)
VALUES (@message_rowid, @kind, @position, @email, @name);

-- name: MessageAddressListByMessage :many
SELECT kind, position, email, name
FROM message_addresses
WHERE message_rowid = @message_rowid
ORDER BY kind, position;

-- name: MessageLabelRoleCreate :exec
INSERT INTO message_label_roles (message_rowid, role)
VALUES (@message_rowid, @role);

-- name: MessageLabelRoleDeleteByMessage :exec
DELETE FROM message_label_roles
WHERE message_rowid = @message_rowid;

-- name: MessageLabelRoleListByMessage :many
SELECT role
FROM message_label_roles
WHERE message_rowid = @message_rowid
ORDER BY role;

-- name: MessageBodyUpsert :exec
INSERT INTO message_bodies (message_rowid, text, quoted, attachments, html)
VALUES (@message_rowid, @text, @quoted, @attachments, @html)
ON CONFLICT (message_rowid) DO UPDATE
SET text = excluded.text,
    quoted = excluded.quoted,
    attachments = excluded.attachments,
    html = excluded.html;

-- name: MessageBodyGetByMessage :one
SELECT message_rowid, text, quoted, attachments, html
FROM message_bodies
WHERE message_rowid = @message_rowid;

-- name: MessageBodyDelete :execrows
DELETE FROM message_bodies
WHERE message_rowid = @message_rowid;

-- name: LocationCreate :execrows
INSERT INTO locations (account_id, mailbox_id, uid, message_rowid)
SELECT account_id, id, @uid, @message_rowid
FROM mailboxes
WHERE id = @mailbox_id;

-- name: LocationGetMessageID :one
SELECT message_rowid
FROM locations
WHERE mailbox_id = @mailbox_id
  AND uid = @uid;

-- name: LocationDelete :execrows
DELETE FROM locations
WHERE mailbox_id = @mailbox_id
  AND uid = @uid;

-- name: MessageGetIDByGmailID :one
SELECT rowid
FROM messages
WHERE account_id = @account_id
  AND gmail_message_id = @gmail_message_id;

-- name: MessageListThreadIDsByMessageIDs :many
SELECT DISTINCT thread_id
FROM messages
WHERE account_id = @account_id
  AND message_id IN (sqlc.slice('message_ids'));

-- name: MessageListThreadIDsByInReplyTo :many
SELECT DISTINCT thread_id
FROM messages
WHERE account_id = @account_id
  AND in_reply_to = @in_reply_to;

-- name: MessageMoveToThread :exec
UPDATE messages
SET thread_id = @to_thread_id
WHERE thread_id = @from_thread_id;

-- name: MessageGetState :one
SELECT thread_id, seen, flagged
FROM messages
WHERE rowid = @rowid;

-- name: MessageDeleteWithoutLocation :many
DELETE FROM messages
WHERE messages.account_id = @account_id
  AND NOT EXISTS (SELECT 1 FROM locations l WHERE l.message_rowid = messages.rowid)
RETURNING thread_id;

-- name: MessageListWithoutBody :many
SELECT m.rowid, l.mailbox_id, l.uid
FROM messages m
JOIN locations l ON l.message_rowid = m.rowid
WHERE m.account_id = @account_id
  AND m.rowid < @before_id
  AND NOT EXISTS (SELECT 1 FROM message_bodies b WHERE b.message_rowid = m.rowid)
ORDER BY m.rowid DESC
LIMIT @limit;

-- name: MessageListWithoutBodyByThread :many
SELECT m.rowid, l.mailbox_id, l.uid
FROM messages m
JOIN locations l ON l.message_rowid = m.rowid
WHERE m.thread_id = @thread_id
  AND NOT EXISTS (SELECT 1 FROM message_bodies b WHERE b.message_rowid = m.rowid)
ORDER BY m.rowid DESC;

-- name: LocationListUIDsByMailbox :many
SELECT uid
FROM locations
WHERE mailbox_id = @mailbox_id
ORDER BY uid;

-- name: LocationCountByMailbox :one
SELECT count(*)
FROM locations
WHERE mailbox_id = @mailbox_id;

-- name: LocationDeleteByMailbox :exec
DELETE FROM locations
WHERE mailbox_id = @mailbox_id;

-- name: MessageCountWithoutBody :one
SELECT count(*)
FROM messages m
WHERE m.account_id = @account_id
  AND NOT EXISTS (SELECT 1 FROM message_bodies b WHERE b.message_rowid = m.rowid);
