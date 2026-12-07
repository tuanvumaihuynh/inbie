-- name: MailboxCreate :one
INSERT INTO mailboxes (account_id, path, delimiter, role, uid_validity, uid_next, highest_modseq, oldest_synced_uid, synced_at)
VALUES (@account_id, @path, @delimiter, @role, @uid_validity, @uid_next, @highest_modseq, @oldest_synced_uid, @synced_at)
RETURNING id;

-- name: MailboxListByAccount :many
SELECT id, account_id, path, delimiter, role, uid_validity, uid_next, highest_modseq, oldest_synced_uid, synced_at
FROM mailboxes
WHERE account_id = @account_id
ORDER BY path;

-- name: MailboxList :many
SELECT id, account_id, path, delimiter, role, uid_validity, uid_next, highest_modseq, oldest_synced_uid, synced_at
FROM mailboxes
ORDER BY account_id, path;

-- name: MailboxUpdate :execrows
UPDATE mailboxes
SET delimiter = @delimiter,
    role = @role,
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
SELECT id, account_id, path, delimiter, role, uid_validity, uid_next, highest_modseq, oldest_synced_uid, synced_at
FROM mailboxes
WHERE id = @id;

-- name: MailboxListThreadCounts :many
SELECT x.mailbox_id,
       CAST(count(DISTINCT m.thread_id) AS INTEGER) AS threads,
       CAST(count(DISTINCT CASE WHEN m.seen = 0 THEN m.thread_id END) AS INTEGER) AS unread
FROM (
    SELECT l.mailbox_id, l.message_rowid FROM locations l
    UNION ALL
    SELECT g.mailbox_id, g.message_rowid FROM message_gmail_labels g
) x
JOIN mailboxes mb ON mb.id = x.mailbox_id
JOIN messages m ON m.rowid = x.message_rowid
WHERE mb.role IN ('trash', 'junk')
   OR NOT (EXISTS (SELECT 1 FROM message_label_roles r WHERE r.message_rowid = m.rowid AND r.role = 'trash')
           OR EXISTS (SELECT 1 FROM locations hl JOIN mailboxes hmb ON hmb.id = hl.mailbox_id
                      WHERE hl.message_rowid = m.rowid AND hmb.role IN ('trash', 'junk')))
GROUP BY x.mailbox_id;
