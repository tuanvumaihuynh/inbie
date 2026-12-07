-- +goose Up
ALTER TABLE accounts ADD COLUMN signature TEXT NOT NULL DEFAULT '';

CREATE TABLE drafts (
    id                    INTEGER PRIMARY KEY,
    message_rowid         INTEGER NOT NULL UNIQUE REFERENCES messages (rowid) ON DELETE CASCADE,
    account_id            INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    kind                  TEXT NOT NULL CHECK (kind IN ('new', 'reply', 'forward')),
    answers_message_rowid INTEGER REFERENCES messages (rowid) ON DELETE SET NULL,
    raw                   BLOB,
    version               INTEGER NOT NULL,
    saved_at              INTEGER NOT NULL
) STRICT;

CREATE INDEX drafts_account_id_saved_at_idx ON drafts (account_id, saved_at) WHERE raw IS NOT NULL;

CREATE TABLE draft_removals (
    id         INTEGER PRIMARY KEY,
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    message_id TEXT NOT NULL
) STRICT;

CREATE INDEX draft_removals_account_id_idx ON draft_removals (account_id);

-- +goose Down
DROP TABLE draft_removals;
DROP TABLE drafts;
ALTER TABLE accounts DROP COLUMN signature;
