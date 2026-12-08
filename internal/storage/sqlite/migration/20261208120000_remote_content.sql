-- +goose Up
CREATE TABLE trusted_senders (
    id         INTEGER PRIMARY KEY,
    sender     TEXT NOT NULL UNIQUE,
    trusted_at INTEGER NOT NULL
) STRICT;

CREATE TABLE remote_content_messages (
    message_rowid INTEGER PRIMARY KEY REFERENCES messages (rowid) ON DELETE CASCADE,
    allowed_at    INTEGER NOT NULL
) STRICT;

-- +goose Down
DROP TABLE remote_content_messages;
DROP TABLE trusted_senders;
