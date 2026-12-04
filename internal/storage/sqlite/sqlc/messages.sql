-- name: MessageGetLastIDBetween :one
SELECT CAST(coalesce(max(rowid), @first_id - 1) AS INTEGER) AS last_id
FROM messages
WHERE rowid >= @first_id
  AND rowid < @end_id;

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
