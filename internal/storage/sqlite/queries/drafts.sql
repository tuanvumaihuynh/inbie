-- name: DraftGetByMessage :one
SELECT id, message_rowid, account_id, kind, answers_message_rowid, version
FROM drafts
WHERE message_rowid = @message_rowid;

-- name: DraftCountPending :one
SELECT count(*)
FROM drafts
WHERE message_rowid = @message_rowid
  AND raw IS NOT NULL;

-- name: DraftUpsert :one
INSERT INTO drafts (message_rowid, account_id, kind, answers_message_rowid, raw, version, saved_at)
VALUES (@message_rowid, @account_id, @kind, @answers_message_rowid, @raw, 1, @saved_at)
ON CONFLICT (message_rowid) DO UPDATE
SET kind = excluded.kind,
    answers_message_rowid = excluded.answers_message_rowid,
    raw = excluded.raw,
    version = drafts.version + 1,
    saved_at = excluded.saved_at
RETURNING id;

-- name: DraftListUploads :many
SELECT d.message_rowid, d.version, d.raw, m.message_id
FROM drafts d
JOIN messages m ON m.rowid = d.message_rowid
WHERE d.account_id = @account_id
  AND d.raw IS NOT NULL
  AND d.saved_at <= @saved_before
ORDER BY d.saved_at;

-- name: DraftMarkUploaded :one
UPDATE drafts
SET raw = NULL
WHERE message_rowid = @message_rowid
  AND version = @version
RETURNING id;

-- name: DraftRemovalCreate :exec
INSERT INTO draft_removals (account_id, message_id)
VALUES (@account_id, @message_id);

-- name: DraftRemovalListByAccount :many
SELECT id, account_id, message_id
FROM draft_removals
WHERE account_id = @account_id
ORDER BY id;

-- name: DraftRemovalDelete :exec
DELETE FROM draft_removals
WHERE id = @id;

-- name: LocationDeleteDraftPlaceholders :exec
DELETE FROM locations
WHERE message_rowid = @message_rowid
  AND uid <= @draft_placeholder_max;

-- name: LocationGetDraftPlaceholderByMessageID :one
SELECT l.uid, l.message_rowid
FROM locations l
JOIN messages m ON m.rowid = l.message_rowid
JOIN drafts d ON d.message_rowid = l.message_rowid
WHERE l.mailbox_id = @mailbox_id
  AND l.uid <= @draft_placeholder_max
  AND m.account_id = @account_id
  AND m.message_id = @message_id
  AND d.raw IS NULL
LIMIT 1;
