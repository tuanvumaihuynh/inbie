-- +goose Up
CREATE TABLE accounts (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    email         TEXT NOT NULL UNIQUE,
    imap_host     TEXT NOT NULL,
    imap_port     INTEGER NOT NULL,
    imap_security TEXT NOT NULL CHECK (imap_security IN ('tls', 'starttls')),
    username      TEXT NOT NULL,
    created_at    INTEGER NOT NULL
) STRICT;

CREATE TABLE mailboxes (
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

CREATE TABLE threads (
    id              INTEGER PRIMARY KEY,
    account_id      INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    gmail_thread_id INTEGER,
    CONSTRAINT threads_account_id_gmail_thread_id_key UNIQUE (account_id, gmail_thread_id),
    CONSTRAINT threads_account_id_id_key UNIQUE (account_id, id)
) STRICT;

CREATE TABLE messages (
    rowid            INTEGER PRIMARY KEY,
    account_id       INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    thread_id        INTEGER NOT NULL,
    gmail_message_id INTEGER,
    message_id       TEXT,
    in_reply_to      TEXT,
    reference_ids    TEXT NOT NULL,
    subject          TEXT NOT NULL,
    from_text        TEXT NOT NULL,
    to_text          TEXT NOT NULL,
    sent_at          INTEGER,
    received_at      INTEGER NOT NULL,
    size             INTEGER NOT NULL,
    seen             INTEGER NOT NULL CHECK (seen IN (0, 1)),
    flagged          INTEGER NOT NULL CHECK (flagged IN (0, 1)),
    has_attachments  INTEGER NOT NULL CHECK (has_attachments IN (0, 1)),
    CONSTRAINT messages_account_id_gmail_message_id_key UNIQUE (account_id, gmail_message_id),
    CONSTRAINT messages_account_id_rowid_key UNIQUE (account_id, rowid),
    CONSTRAINT messages_account_id_thread_id_fkey FOREIGN KEY (account_id, thread_id)
        REFERENCES threads (account_id, id) ON DELETE CASCADE
) STRICT;
CREATE INDEX messages_account_id_message_id_idx ON messages (account_id, message_id);
CREATE INDEX messages_account_id_in_reply_to_idx ON messages (account_id, in_reply_to);
CREATE INDEX messages_thread_id_idx ON messages (thread_id);

CREATE TABLE message_label_roles (
    message_rowid INTEGER NOT NULL REFERENCES messages (rowid) ON DELETE CASCADE,
    role          TEXT NOT NULL CHECK (role IN ('inbox', 'sent', 'drafts', 'archive', 'trash', 'all')),
    CONSTRAINT message_label_roles_pkey PRIMARY KEY (message_rowid, role)
) WITHOUT ROWID, STRICT;
CREATE INDEX message_label_roles_role_message_rowid_idx ON message_label_roles (role, message_rowid);

CREATE TABLE message_addresses (
    message_rowid INTEGER NOT NULL REFERENCES messages (rowid) ON DELETE CASCADE,
    kind          TEXT NOT NULL CHECK (kind IN ('from', 'to', 'cc', 'bcc', 'delivered_to')),
    position      INTEGER NOT NULL,
    email         TEXT NOT NULL,
    name          TEXT NOT NULL,
    CONSTRAINT message_addresses_pkey PRIMARY KEY (message_rowid, kind, position)
) WITHOUT ROWID, STRICT;
CREATE INDEX message_addresses_email_message_rowid_idx ON message_addresses (email, message_rowid);
CREATE UNIQUE INDEX message_addresses_delivered_to_key ON message_addresses (message_rowid) WHERE kind = 'delivered_to';

CREATE TABLE message_bodies (
    message_rowid INTEGER PRIMARY KEY REFERENCES messages (rowid) ON DELETE CASCADE,
    text          TEXT NOT NULL,
    quoted        TEXT NOT NULL,
    attachments   TEXT NOT NULL,
    html          TEXT
) STRICT;

CREATE TABLE locations (
    account_id    INTEGER NOT NULL,
    mailbox_id    INTEGER NOT NULL,
    uid           INTEGER NOT NULL,
    message_rowid INTEGER NOT NULL,
    CONSTRAINT locations_pkey PRIMARY KEY (mailbox_id, uid),
    CONSTRAINT locations_account_id_mailbox_id_fkey FOREIGN KEY (account_id, mailbox_id)
        REFERENCES mailboxes (account_id, id) ON DELETE CASCADE,
    CONSTRAINT locations_account_id_message_rowid_fkey FOREIGN KEY (account_id, message_rowid)
        REFERENCES messages (account_id, rowid) ON DELETE CASCADE
) WITHOUT ROWID, STRICT;
CREATE INDEX locations_account_id_mailbox_id_message_rowid_idx ON locations (account_id, mailbox_id, message_rowid);
CREATE INDEX locations_message_rowid_idx ON locations (message_rowid);

CREATE VIRTUAL TABLE messages_fts USING fts5(
    subject, from_text, to_text, body, quoted, attachments,
    content = '',
    contentless_delete = 1,
    tokenize = 'unicode61 remove_diacritics 2',
    prefix = '2 3'
);

-- +goose StatementBegin
CREATE TRIGGER messages_after_insert_fts AFTER INSERT ON messages BEGIN
    INSERT INTO messages_fts (rowid, subject, from_text, to_text, body, quoted, attachments)
    VALUES (new.rowid, new.subject, new.from_text, new.to_text, '', '', '');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER messages_before_update_keep_id BEFORE UPDATE ON messages WHEN old.rowid IS NOT new.rowid BEGIN
    SELECT RAISE(ABORT, 'a message id never changes');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER messages_after_update_fts AFTER UPDATE OF subject, from_text, to_text ON messages BEGIN
    DELETE FROM messages_fts WHERE rowid = new.rowid;
    INSERT INTO messages_fts (rowid, subject, from_text, to_text, body, quoted, attachments)
    SELECT new.rowid, new.subject, new.from_text, new.to_text,
           coalesce(b.text, ''), coalesce(b.quoted, ''), coalesce(b.attachments, '')
    FROM (SELECT 1) LEFT JOIN message_bodies b ON b.message_rowid = new.rowid;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER messages_after_delete_fts AFTER DELETE ON messages BEGIN
    DELETE FROM messages_fts WHERE rowid = old.rowid;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER message_bodies_after_insert_fts AFTER INSERT ON message_bodies BEGIN
    DELETE FROM messages_fts WHERE rowid = new.message_rowid;
    INSERT INTO messages_fts (rowid, subject, from_text, to_text, body, quoted, attachments)
    SELECT m.rowid, m.subject, m.from_text, m.to_text, new.text, new.quoted, new.attachments
    FROM messages m WHERE m.rowid = new.message_rowid;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER message_bodies_after_update_fts AFTER UPDATE ON message_bodies BEGIN
    DELETE FROM messages_fts WHERE rowid = new.message_rowid;
    INSERT INTO messages_fts (rowid, subject, from_text, to_text, body, quoted, attachments)
    SELECT m.rowid, m.subject, m.from_text, m.to_text, new.text, new.quoted, new.attachments
    FROM messages m WHERE m.rowid = new.message_rowid;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER message_bodies_after_delete_fts AFTER DELETE ON message_bodies BEGIN
    DELETE FROM messages_fts WHERE rowid = old.message_rowid;
    INSERT INTO messages_fts (rowid, subject, from_text, to_text, body, quoted, attachments)
    SELECT m.rowid, m.subject, m.from_text, m.to_text, '', '', ''
    FROM messages m WHERE m.rowid = old.message_rowid;
END;
-- +goose StatementEnd

-- +goose Down
DROP TABLE messages_fts;
DROP TABLE locations;
DROP TABLE message_bodies;
DROP TABLE message_addresses;
DROP TABLE message_label_roles;
DROP TABLE messages;
DROP TABLE threads;
DROP TABLE mailboxes;
DROP TABLE accounts;
