-- name: TrustedSenderUpsert :exec
INSERT INTO trusted_senders (sender, trusted_at)
VALUES (@sender, @trusted_at)
ON CONFLICT (sender) DO NOTHING;

-- name: TrustedSenderList :many
SELECT id, sender, trusted_at
FROM trusted_senders
ORDER BY sender;

-- name: TrustedSenderDelete :execrows
DELETE FROM trusted_senders
WHERE sender = @sender;

-- name: RemoteContentMessageUpsert :exec
INSERT INTO remote_content_messages (message_rowid, allowed_at)
VALUES (@message_rowid, @allowed_at)
ON CONFLICT (message_rowid) DO NOTHING;

-- name: RemoteContentMessageListByThread :many
SELECT r.message_rowid
FROM remote_content_messages r
JOIN messages m ON m.rowid = r.message_rowid
WHERE m.thread_id = @thread_id;

-- name: MessageAddressListCorrespondents :many
SELECT a.email
FROM message_addresses a
WHERE a.email IN (sqlc.slice('emails'))
  AND a.kind IN ('from', 'to', 'cc', 'bcc')
  AND (
      EXISTS (
          SELECT 1
          FROM message_label_roles r
          WHERE r.message_rowid = a.message_rowid
            AND r.role = 'sent'
      )
      OR EXISTS (
          SELECT 1
          FROM locations l
          JOIN mailboxes mb ON mb.id = l.mailbox_id
          WHERE l.message_rowid = a.message_rowid
            AND mb.role = 'sent'
      )
  );

-- name: AccountListEmails :many
SELECT email
FROM accounts;
