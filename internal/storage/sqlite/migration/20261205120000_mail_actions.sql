-- +goose Up
ALTER TABLE messages ADD COLUMN answered INTEGER NOT NULL DEFAULT 0 CHECK (answered IN (0, 1));

CREATE INDEX messages_unseen_thread_id_idx ON messages (thread_id) WHERE seen = 0;

CREATE TABLE pending_changes (
    id              INTEGER PRIMARY KEY,
    account_id      INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    message_rowid   INTEGER NOT NULL REFERENCES messages (rowid) ON DELETE CASCADE,
    kind            TEXT NOT NULL CHECK (kind IN ('seen', 'flagged', 'answered', 'inbox', 'move')),
    value           INTEGER CHECK (value IN (0, 1)),
    from_mailbox_id INTEGER REFERENCES mailboxes (id) ON DELETE CASCADE,
    from_uid        INTEGER,
    to_mailbox_id   INTEGER REFERENCES mailboxes (id) ON DELETE CASCADE,
    version         INTEGER NOT NULL,
    CONSTRAINT pending_changes_message_rowid_kind_key UNIQUE (message_rowid, kind),
    CONSTRAINT pending_changes_move_check CHECK ((kind = 'move') = (value IS NULL AND from_mailbox_id IS NOT NULL AND from_uid IS NOT NULL AND to_mailbox_id IS NOT NULL))
) STRICT;

CREATE INDEX pending_changes_account_id_id_idx ON pending_changes (account_id, id);
CREATE INDEX pending_changes_from_mailbox_id_from_uid_idx ON pending_changes (from_mailbox_id, from_uid);

-- +goose Down
DROP TABLE pending_changes;
DROP INDEX messages_unseen_thread_id_idx;
ALTER TABLE messages DROP COLUMN answered;
