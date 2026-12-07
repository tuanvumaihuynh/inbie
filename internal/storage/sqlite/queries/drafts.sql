-- name: DraftGetByMessage :one
SELECT message_rowid, account_id, kind, answers_message_rowid, version
FROM drafts
WHERE message_rowid = @message_rowid;

-- name: DraftCountPending :one
SELECT count(*)
FROM drafts
WHERE message_rowid = @message_rowid
  AND raw IS NOT NULL;

-- name: DraftUpsert :exec
INSERT INTO drafts (message_rowid, account_id, kind, answers_message_rowid, raw, version, saved_at)
VALUES (@message_rowid, @account_id, @kind, @answers_message_rowid, @raw, 1, @saved_at)
ON CONFLICT (message_rowid) DO UPDATE
SET kind = excluded.kind,
    answers_message_rowid = excluded.answers_message_rowid,
    raw = excluded.raw,
    version = drafts.version + 1,
    saved_at = excluded.saved_at;

-- name: DraftListUploads :many
SELECT d.message_rowid, d.version, d.raw, m.message_id
FROM drafts d
JOIN messages m ON m.rowid = d.message_rowid
WHERE d.account_id = @account_id
  AND d.raw IS NOT NULL
  AND d.saved_at <= @saved_before
ORDER BY d.saved_at;

-- name: DraftMarkUploaded :execrows
UPDATE drafts
SET raw = NULL
WHERE message_rowid = @message_rowid
  AND version = @version;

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
