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
    subject, from_text, to_text, sent_at, received_at, size, seen, flagged, answered, has_attachments
) VALUES (
    @rowid, @account_id, @thread_id, @gmail_message_id, @message_id, @in_reply_to, @reference_ids,
    @subject, @from_text, @to_text, @sent_at, @received_at, @size, @seen, @flagged, @answered, @has_attachments
);

-- name: MessageGetByID :one
SELECT rowid, account_id, thread_id, gmail_message_id, message_id, in_reply_to, reference_ids,
       subject, from_text, to_text, sent_at, received_at, size, seen, flagged, has_attachments, answered
FROM messages
WHERE rowid = @rowid;

-- name: MessageExists :one
SELECT EXISTS (SELECT 1 FROM messages WHERE rowid = @rowid) AS found;

-- name: MessageUpdateFlags :execrows
UPDATE messages
SET seen = @seen,
    flagged = @flagged,
    answered = @answered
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
SELECT account_id, thread_id, seen, flagged, answered
FROM messages
WHERE rowid = @rowid;

-- name: MessageDeleteWithoutLocation :many
DELETE FROM messages
WHERE messages.account_id = @account_id
  AND NOT EXISTS (SELECT 1 FROM locations l WHERE l.message_rowid = messages.rowid)
  AND NOT EXISTS (SELECT 1 FROM drafts d WHERE d.message_rowid = messages.rowid AND d.raw IS NOT NULL)
RETURNING rowid, thread_id;

-- name: MessageListWithoutBody :many
SELECT m.rowid, l.mailbox_id, l.uid
FROM messages m
JOIN locations l ON l.message_rowid = m.rowid
WHERE m.account_id = @account_id
  AND m.rowid < @before_id
  AND l.uid > 0
  AND NOT EXISTS (SELECT 1 FROM message_bodies b WHERE b.message_rowid = m.rowid)
ORDER BY m.rowid DESC
LIMIT @limit;

-- name: MessageListWithoutBodyByThread :many
SELECT m.rowid, l.mailbox_id, l.uid
FROM messages m
JOIN locations l ON l.message_rowid = m.rowid
WHERE m.thread_id = @thread_id
  AND l.uid > 0
  AND NOT EXISTS (SELECT 1 FROM message_bodies b WHERE b.message_rowid = m.rowid)
ORDER BY m.rowid DESC;

-- name: LocationListUIDsByMailbox :many
SELECT uid
FROM locations
WHERE mailbox_id = @mailbox_id
  AND uid > 0
ORDER BY uid;

-- name: LocationCountByMailbox :one
SELECT count(*)
FROM locations
WHERE mailbox_id = @mailbox_id
  AND uid > 0;

-- name: LocationDeleteByMailbox :exec
DELETE FROM locations
WHERE mailbox_id = @mailbox_id
  AND uid > @draft_placeholder_max;

-- name: MessageCountWithoutBody :one
SELECT count(*)
FROM messages m
WHERE m.account_id = @account_id
  AND NOT EXISTS (SELECT 1 FROM message_bodies b WHERE b.message_rowid = m.rowid);

-- name: MessageListByIDsWithSnippet :many
SELECT m.rowid, m.thread_id, m.account_id, m.subject, m.received_at,
       CAST(coalesce(substr(b.text, 1, @snippet_chars), '') AS TEXT) AS snippet
FROM messages m
LEFT JOIN message_bodies b ON b.message_rowid = m.rowid
WHERE m.rowid IN (sqlc.slice('ids'));

-- name: MessageListStatesByThreads :many
SELECT m.thread_id, m.rowid, m.seen, m.flagged, m.answered, m.has_attachments,
       CAST(EXISTS (SELECT 1 FROM message_label_roles r WHERE r.message_rowid = m.rowid AND r.role = 'trash')
            OR EXISTS (SELECT 1 FROM locations l JOIN mailboxes mb ON mb.id = l.mailbox_id
                       WHERE l.message_rowid = m.rowid AND mb.role = 'trash') AS INTEGER) AS trashed,
       CAST(EXISTS (SELECT 1 FROM locations l JOIN mailboxes mb ON mb.id = l.mailbox_id
                    WHERE l.message_rowid = m.rowid AND mb.role = 'junk') AS INTEGER) AS junk,
       CAST(EXISTS (SELECT 1 FROM message_label_roles r WHERE r.message_rowid = m.rowid AND r.role IN ('sent', 'drafts'))
            OR EXISTS (SELECT 1 FROM locations l JOIN mailboxes mb ON mb.id = l.mailbox_id
                       WHERE l.message_rowid = m.rowid AND mb.role IN ('sent', 'drafts')) AS INTEGER) AS sent,
       CAST(coalesce(a.email, '') AS TEXT) AS from_email,
       CAST(coalesce(a.name, '') AS TEXT) AS from_name,
       CAST(coalesce(d.email, '') AS TEXT) AS delivered_to
FROM messages m
LEFT JOIN message_addresses a ON a.message_rowid = m.rowid AND a.kind = 'from' AND a.position = 0
LEFT JOIN message_addresses d ON d.message_rowid = m.rowid AND d.kind = 'delivered_to' AND d.position = 0
WHERE m.thread_id IN (sqlc.slice('thread_ids'))
ORDER BY m.thread_id, m.rowid;

-- name: MessageListByThread :many
SELECT rowid, account_id, thread_id, gmail_message_id, message_id, in_reply_to, reference_ids,
       subject, from_text, to_text, sent_at, received_at, size, seen, flagged, has_attachments, answered
FROM messages
WHERE thread_id = @thread_id
ORDER BY rowid;

-- name: MessageAddressListByThread :many
SELECT a.message_rowid, a.kind, a.position, a.email, a.name
FROM message_addresses a
JOIN messages m ON m.rowid = a.message_rowid
WHERE m.thread_id = @thread_id
ORDER BY a.message_rowid, a.kind, a.position;

-- name: MessageBodyListByThread :many
SELECT b.message_rowid, b.text, b.quoted, b.attachments, b.html
FROM message_bodies b
JOIN messages m ON m.rowid = b.message_rowid
WHERE m.thread_id = @thread_id;

-- name: MessageAddressListEmailsByPrefix :many
SELECT email, CAST(count(*) AS INTEGER) AS uses
FROM (
    SELECT email
    FROM message_addresses
    WHERE email >= @prefix
      AND email < @prefix_end
      AND kind != 'delivered_to'
    LIMIT @scan_limit
)
GROUP BY email
ORDER BY uses DESC, email
LIMIT @limit;

-- name: MessageAddressGetLatestName :one
SELECT name
FROM message_addresses
WHERE email = @email
  AND name != ''
ORDER BY message_rowid DESC
LIMIT 1;

-- name: LocationListWithoutBodyByUIDs :many
SELECT l.message_rowid, l.uid
FROM locations l
WHERE l.mailbox_id = @mailbox_id
  AND l.uid IN (sqlc.slice('uids'))
  AND NOT EXISTS (SELECT 1 FROM message_bodies b WHERE b.message_rowid = l.message_rowid)
ORDER BY l.message_rowid DESC;

-- name: MessageListThreadIDsByIDs :many
SELECT DISTINCT thread_id
FROM messages
WHERE rowid IN (sqlc.slice('ids'))
ORDER BY thread_id;

-- name: MessageRoleListByThread :many
SELECT r.message_rowid, r.role
FROM message_label_roles r
JOIN messages m ON m.rowid = r.message_rowid
WHERE m.thread_id = @thread_id
UNION
SELECT l.message_rowid, CAST(mb.role AS TEXT) AS role
FROM locations l
JOIN mailboxes mb ON mb.id = l.mailbox_id
JOIN messages m ON m.rowid = l.message_rowid
WHERE m.thread_id = @thread_id
  AND mb.role IS NOT NULL
ORDER BY 1, 2;

-- name: LocationListByThread :many
SELECT l.message_rowid, l.mailbox_id, l.uid
FROM locations l
JOIN messages m ON m.rowid = l.message_rowid
WHERE m.thread_id = @thread_id
ORDER BY l.message_rowid, l.mailbox_id;

-- name: LocationListByMessage :many
SELECT mailbox_id, uid
FROM locations
WHERE message_rowid = @message_rowid
ORDER BY mailbox_id;

-- name: LocationMove :execrows
UPDATE locations
SET mailbox_id = @to_mailbox_id,
    uid = @to_uid
WHERE mailbox_id = @mailbox_id
  AND uid = @uid;

-- name: MessageGetAccountAndThread :one
SELECT account_id, thread_id
FROM messages
WHERE rowid = @rowid;

-- name: MessageLabelRoleListByThread :many
SELECT r.message_rowid, r.role
FROM message_label_roles r
JOIN messages m ON m.rowid = r.message_rowid
WHERE m.thread_id = @thread_id
ORDER BY r.message_rowid, r.role;

-- name: MessageLabelRoleDelete :exec
DELETE FROM message_label_roles
WHERE message_rowid = @message_rowid
  AND role = @role;

-- name: MessageAddressListDeliveredTo :many
SELECT a.email, a.message_count, m.received_at
FROM (
    SELECT d.email, CAST(count(*) AS INTEGER) AS message_count, max(d.message_rowid) AS last_rowid
    FROM message_addresses d
    WHERE d.kind = 'delivered_to'
      AND NOT EXISTS (SELECT 1 FROM message_label_roles r WHERE r.message_rowid = d.message_rowid AND r.role = 'sent')
      AND NOT EXISTS (
          SELECT 1
          FROM locations l
          JOIN mailboxes mb ON mb.id = l.mailbox_id
          WHERE l.message_rowid = d.message_rowid
            AND mb.role = 'sent'
      )
    GROUP BY d.email
    ORDER BY message_count DESC, d.email
    LIMIT @limit
) a
JOIN messages m ON m.rowid = a.last_rowid
ORDER BY a.message_count DESC, a.email;

-- name: MessageAddressGetLatestDeliveredToAccount :one
SELECT m.account_id
FROM message_addresses a
JOIN messages m ON m.rowid = a.message_rowid
WHERE a.email = @email
  AND a.kind = 'delivered_to'
  AND NOT EXISTS (SELECT 1 FROM message_label_roles r WHERE r.message_rowid = a.message_rowid AND r.role = 'sent')
  AND NOT EXISTS (
      SELECT 1
      FROM locations l
      JOIN mailboxes mb ON mb.id = l.mailbox_id
      WHERE l.message_rowid = a.message_rowid
        AND mb.role = 'sent'
  )
ORDER BY a.message_rowid DESC
LIMIT 1;

-- name: MessageGmailLabelCreate :exec
INSERT INTO message_gmail_labels (message_rowid, mailbox_id)
VALUES (@message_rowid, @mailbox_id)
ON CONFLICT DO NOTHING;

-- name: MessageGmailLabelDelete :exec
DELETE FROM message_gmail_labels
WHERE message_rowid = @message_rowid
  AND mailbox_id = @mailbox_id;

-- name: MessageGmailLabelListByMessage :many
SELECT mailbox_id
FROM message_gmail_labels
WHERE message_rowid = @message_rowid
ORDER BY mailbox_id;

-- name: MessageGmailLabelListByThread :many
SELECT g.message_rowid, g.mailbox_id
FROM message_gmail_labels g
JOIN messages m ON m.rowid = g.message_rowid
WHERE m.thread_id = @thread_id
ORDER BY g.message_rowid, g.mailbox_id;

-- name: MessageAttachmentCreate :exec
INSERT INTO message_attachments (message_rowid, position, part, name, mime_type, size, content_id, inline)
VALUES (@message_rowid, @position, @part, @name, @mime_type, @size, @content_id, @inline);

-- name: MessageAttachmentDeleteByMessage :exec
DELETE FROM message_attachments
WHERE message_rowid = @message_rowid;

-- name: MessageAttachmentListByMessage :many
SELECT message_rowid, position, part, name, mime_type, size, content_id, inline
FROM message_attachments
WHERE message_rowid = @message_rowid
ORDER BY position;

-- name: MessageAttachmentListByThread :many
SELECT a.message_rowid, a.position, a.part, a.name, a.mime_type, a.size, a.content_id, a.inline
FROM message_attachments a
JOIN messages m ON m.rowid = a.message_rowid
WHERE m.thread_id = @thread_id
ORDER BY a.message_rowid, a.position;

-- name: MessageAttachmentGetByPart :one
SELECT message_rowid, position, part, name, mime_type, size, content_id, inline
FROM message_attachments
WHERE message_rowid = @message_rowid
  AND part = @part;

-- name: MessageAttachmentGetByContentID :one
SELECT message_rowid, position, part, name, mime_type, size, content_id, inline
FROM message_attachments
WHERE message_rowid = @message_rowid
  AND content_id = @content_id
ORDER BY position
LIMIT 1;

-- name: MessageUpdateDraft :execrows
UPDATE messages
SET message_id = @message_id,
    in_reply_to = @in_reply_to,
    reference_ids = @reference_ids,
    subject = @subject,
    from_text = @from_text,
    to_text = @to_text,
    sent_at = @sent_at,
    received_at = @received_at,
    size = @size,
    has_attachments = @has_attachments
WHERE rowid = @rowid;

-- name: MessageAddressDeleteByMessage :exec
DELETE FROM message_addresses
WHERE message_rowid = @message_rowid;

-- name: MessageSetGmailID :exec
UPDATE messages
SET gmail_message_id = @gmail_message_id
WHERE rowid = @rowid;

-- name: MessageIsDraft :one
SELECT EXISTS (SELECT 1 FROM drafts d WHERE d.message_rowid = @rowid)
    OR EXISTS (SELECT 1 FROM message_label_roles r WHERE r.message_rowid = @rowid AND r.role = 'drafts')
    OR EXISTS (
        SELECT 1
        FROM locations l
        JOIN mailboxes mb ON mb.id = l.mailbox_id
        WHERE l.message_rowid = @rowid
          AND mb.role = 'drafts'
    ) AS draft;

-- name: LocationListThreadIDsByUIDs :many
SELECT l.uid, m.thread_id
FROM locations l
JOIN messages m ON m.rowid = l.message_rowid
WHERE l.mailbox_id = @mailbox_id
  AND l.uid IN (sqlc.slice('uids'));
