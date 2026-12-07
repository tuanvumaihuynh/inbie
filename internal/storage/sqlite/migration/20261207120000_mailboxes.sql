-- +goose NO TRANSACTION
-- +goose Up
PRAGMA foreign_keys = OFF;

BEGIN IMMEDIATE;

CREATE TABLE mailboxes_new (
    id                INTEGER PRIMARY KEY,
    account_id        INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    path              TEXT NOT NULL,
    delimiter         TEXT NOT NULL,
    role              TEXT CHECK (role IN ('inbox', 'sent', 'drafts', 'archive', 'trash', 'all', 'junk')),
    uid_validity      INTEGER NOT NULL,
    uid_next          INTEGER NOT NULL,
    highest_modseq    INTEGER NOT NULL,
    oldest_synced_uid INTEGER,
    synced_at         INTEGER,
    CONSTRAINT mailboxes_account_id_path_key UNIQUE (account_id, path),
    CONSTRAINT mailboxes_account_id_id_key UNIQUE (account_id, id)
) STRICT;

INSERT INTO mailboxes_new (id, account_id, path, delimiter, role, uid_validity, uid_next, highest_modseq, oldest_synced_uid, synced_at)
SELECT id, account_id, path, '', role, uid_validity, uid_next, highest_modseq, oldest_synced_uid, synced_at
FROM mailboxes;

DROP TABLE mailboxes;

ALTER TABLE mailboxes_new RENAME TO mailboxes;

CREATE TABLE pending_changes_new (
    id              INTEGER PRIMARY KEY,
    account_id      INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    message_rowid   INTEGER NOT NULL REFERENCES messages (rowid) ON DELETE CASCADE,
    kind            TEXT NOT NULL CHECK (kind IN ('seen', 'flagged', 'answered', 'inbox', 'move', 'label')),
    value           INTEGER CHECK (value IN (0, 1)),
    from_mailbox_id INTEGER REFERENCES mailboxes (id) ON DELETE CASCADE,
    from_uid        INTEGER,
    to_mailbox_id   INTEGER REFERENCES mailboxes (id) ON DELETE CASCADE,
    version         INTEGER NOT NULL,
    CONSTRAINT pending_changes_move_check CHECK ((kind = 'move') = (value IS NULL AND from_mailbox_id IS NOT NULL AND from_uid IS NOT NULL AND to_mailbox_id IS NOT NULL)),
    CONSTRAINT pending_changes_label_check CHECK ((kind = 'label') = (value IS NOT NULL AND to_mailbox_id IS NOT NULL))
) STRICT;

INSERT INTO pending_changes_new (id, account_id, message_rowid, kind, value, from_mailbox_id, from_uid, to_mailbox_id, version)
SELECT id, account_id, message_rowid, kind, value, from_mailbox_id, from_uid, to_mailbox_id, version
FROM pending_changes;

DROP TABLE pending_changes;

ALTER TABLE pending_changes_new RENAME TO pending_changes;

CREATE UNIQUE INDEX pending_changes_message_rowid_kind_key ON pending_changes (message_rowid, kind) WHERE kind != 'label';
CREATE UNIQUE INDEX pending_changes_message_rowid_to_mailbox_id_key ON pending_changes (message_rowid, to_mailbox_id) WHERE kind = 'label';
CREATE INDEX pending_changes_account_id_id_idx ON pending_changes (account_id, id);
CREATE INDEX pending_changes_from_mailbox_id_from_uid_idx ON pending_changes (from_mailbox_id, from_uid);

CREATE TABLE message_gmail_labels (
    message_rowid INTEGER NOT NULL REFERENCES messages (rowid) ON DELETE CASCADE,
    mailbox_id    INTEGER NOT NULL REFERENCES mailboxes (id) ON DELETE CASCADE,
    CONSTRAINT message_gmail_labels_pkey PRIMARY KEY (message_rowid, mailbox_id)
) WITHOUT ROWID, STRICT;
CREATE INDEX message_gmail_labels_mailbox_id_message_rowid_idx ON message_gmail_labels (mailbox_id, message_rowid);

CREATE TABLE message_attachments (
    message_rowid INTEGER NOT NULL REFERENCES messages (rowid) ON DELETE CASCADE,
    position      INTEGER NOT NULL,
    part          TEXT NOT NULL,
    name          TEXT NOT NULL,
    mime_type     TEXT NOT NULL,
    size          INTEGER NOT NULL,
    content_id    TEXT,
    inline        INTEGER NOT NULL CHECK (inline IN (0, 1)),
    CONSTRAINT message_attachments_pkey PRIMARY KEY (message_rowid, position)
) WITHOUT ROWID, STRICT;

DELETE FROM message_bodies
WHERE message_rowid IN (SELECT rowid FROM messages WHERE has_attachments)
   OR html LIKE '%cid:%';

COMMIT;

PRAGMA foreign_keys = ON;

-- +goose Down
PRAGMA foreign_keys = OFF;

BEGIN IMMEDIATE;

DROP TABLE message_attachments;
DROP TABLE message_gmail_labels;

DELETE FROM pending_changes WHERE kind = 'label';

CREATE TABLE pending_changes_old (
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

INSERT INTO pending_changes_old SELECT * FROM pending_changes;
DROP TABLE pending_changes;
ALTER TABLE pending_changes_old RENAME TO pending_changes;
CREATE INDEX pending_changes_account_id_id_idx ON pending_changes (account_id, id);
CREATE INDEX pending_changes_from_mailbox_id_from_uid_idx ON pending_changes (from_mailbox_id, from_uid);

DELETE FROM pending_changes WHERE from_mailbox_id IN (SELECT id FROM mailboxes WHERE role = 'junk')
   OR to_mailbox_id IN (SELECT id FROM mailboxes WHERE role = 'junk');
DELETE FROM locations WHERE mailbox_id IN (SELECT id FROM mailboxes WHERE role = 'junk');
DELETE FROM mailboxes WHERE role = 'junk';

CREATE TABLE mailboxes_old (
    id                INTEGER PRIMARY KEY,
    account_id        INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    path              TEXT NOT NULL,
    role              TEXT CHECK (role IN ('inbox', 'sent', 'drafts', 'archive', 'trash', 'all')),
    uid_validity      INTEGER NOT NULL,
    uid_next          INTEGER NOT NULL,
    highest_modseq    INTEGER NOT NULL,
    oldest_synced_uid INTEGER,
    synced_at         INTEGER,
    CONSTRAINT mailboxes_account_id_path_key UNIQUE (account_id, path),
    CONSTRAINT mailboxes_account_id_id_key UNIQUE (account_id, id)
) STRICT;

INSERT INTO mailboxes_old (id, account_id, path, role, uid_validity, uid_next, highest_modseq, oldest_synced_uid, synced_at)
SELECT id, account_id, path, role, uid_validity, uid_next, highest_modseq, oldest_synced_uid, synced_at
FROM mailboxes;

DROP TABLE mailboxes;

ALTER TABLE mailboxes_old RENAME TO mailboxes;

COMMIT;

PRAGMA foreign_keys = ON;
