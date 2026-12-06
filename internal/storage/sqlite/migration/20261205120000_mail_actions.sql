-- +goose Up
ALTER TABLE accounts ADD COLUMN smtp_host TEXT NOT NULL DEFAULT '';
ALTER TABLE accounts ADD COLUMN smtp_port INTEGER NOT NULL DEFAULT 0;
ALTER TABLE accounts ADD COLUMN smtp_security TEXT NOT NULL DEFAULT '' CHECK (smtp_security IN ('', 'tls', 'starttls'));

UPDATE accounts
SET smtp_host = 'smtp.gmail.com',
    smtp_port = 465,
    smtp_security = 'tls'
WHERE lower(imap_host) = 'imap.gmail.com';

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

CREATE TABLE outbox (
    id                    INTEGER PRIMARY KEY AUTOINCREMENT,
    account_id            INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    sender                TEXT NOT NULL,
    to_addresses          TEXT NOT NULL,
    subject               TEXT NOT NULL,
    recipients            TEXT NOT NULL,
    raw                   BLOB NOT NULL,
    answers_message_rowid INTEGER REFERENCES messages (rowid) ON DELETE SET NULL,
    send_at               INTEGER NOT NULL,
    sending_at            INTEGER,
    error                 TEXT NOT NULL,
    failed                INTEGER NOT NULL CHECK (failed IN (0, 1))
) STRICT;

CREATE INDEX outbox_account_id_send_at_idx ON outbox (account_id, send_at);

-- +goose Down
DROP TABLE outbox;
DROP TABLE pending_changes;
DROP INDEX messages_unseen_thread_id_idx;
ALTER TABLE messages DROP COLUMN answered;
ALTER TABLE accounts DROP COLUMN smtp_security;
ALTER TABLE accounts DROP COLUMN smtp_port;
ALTER TABLE accounts DROP COLUMN smtp_host;
