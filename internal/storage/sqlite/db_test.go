package sqlite_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
)

func openTestDB(t *testing.T) *sqlite.DB {
	t.Helper()

	db, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "inbie.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	require.NoError(t, sqlite.Migrate(t.Context(), db))

	return db
}

type fixture struct {
	db       *sqlite.DB
	accounts *sqlite.AccountStore
	messages *sqlite.MessageStore
	search   *sqlite.SearchStore
	account  domain.Account
	thread   domain.Thread
}

func newFixture(t *testing.T) fixture {
	t.Helper()

	db := openTestDB(t)
	f := fixture{
		db:       db,
		accounts: sqlite.NewAccountStore(db, gen.Queries{}),
		messages: sqlite.NewMessageStore(db, gen.Queries{}),
		search:   sqlite.NewSearchStore(db),
		account:  testAccount("me@stint.dev"),
	}

	var err error
	f.account.ID, err = f.accounts.CreateAccount(t.Context(), f.account)
	require.NoError(t, err)

	f.thread = domain.Thread{AccountID: f.account.ID}
	f.thread.ID, err = f.messages.CreateThread(t.Context(), f.thread)
	require.NoError(t, err)

	return f
}

func testAccount(email string) domain.Account {
	return domain.Account{
		Email:        email,
		IMAPHost:     "imap.stint.dev",
		IMAPPort:     993,
		IMAPSecurity: domain.IMAPSecurityTLS,
		Username:     email,
		CreatedAt:    time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC),
	}
}

func (f fixture) testMessage(subject string, receivedAt time.Time) domain.Message {
	return domain.Message{
		AccountID: f.account.ID,
		ThreadID:  f.thread.ID,
		Subject:   subject,
		Addresses: []domain.Address{
			{Kind: domain.AddressKindFrom, Email: "lena@nordicstudio.co", Name: "Lena Hoffmann"},
			{Kind: domain.AddressKindTo, Email: "me@stint.dev"},
		},
		LabelRoles: []domain.MailboxRole{domain.MailboxRoleInbox},
		ReceivedAt: receivedAt,
		Size:       1024,
	}
}

func (f fixture) createMessage(t *testing.T, message domain.Message) domain.MessageID {
	t.Helper()

	id, err := f.messages.CreateMessage(t.Context(), message)
	require.NoError(t, err)

	return id
}

func createMailbox(t *testing.T, mailboxes *sqlite.MailboxStore, mailbox domain.Mailbox) domain.Mailbox {
	t.Helper()

	var err error
	mailbox.ID, err = mailboxes.CreateMailbox(t.Context(), mailbox)
	require.NoError(t, err)

	return mailbox
}

func TestMigrateFreshFile(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)

	var tables []string
	rows, err := sqlite.Writer(db).QueryContext(ctx, `SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name NOT LIKE 'messages_fts_%' ORDER BY name`)
	require.NoError(t, err)
	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))
		tables = append(tables, name)
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())

	require.Equal(t, []string{
		"accounts", "goose_db_version", "locations", "mailboxes", "message_addresses",
		"message_bodies", "message_label_roles", "messages", "messages_fts", "outbox", "pending_changes", "threads",
	}, tables)

	require.NoError(t, sqlite.Migrate(ctx, db), "a second run applies nothing")
}

func TestTablesAreStrict(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	var loose []string
	rows, err := sqlite.Writer(f.db).QueryContext(ctx, `SELECT name FROM pragma_table_list
WHERE schema = 'main' AND type = 'table' AND NOT strict
  AND name NOT LIKE 'sqlite_%' AND name NOT LIKE 'messages_fts%' AND name != 'goose_db_version'`)
	require.NoError(t, err)
	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))
		loose = append(loose, name)
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	require.Empty(t, loose)

	id := f.createMessage(t, f.testMessage("license", testTime(0)))

	for _, tt := range []struct {
		name  string
		query string
		args  []any
		want  string
	}{
		{
			name:  "text in an integer column",
			query: `UPDATE messages SET size = ? WHERE rowid = ?`,
			args:  []any{"large", int64(id)},
			want:  "cannot store TEXT value in INTEGER column messages.size",
		},
		{
			name:  "text as an id",
			query: `INSERT INTO threads (account_id) VALUES (?)`,
			args:  []any{"me@stint.dev"},
			want:  "cannot store TEXT value in INTEGER column threads.account_id",
		},
		{
			name:  "bytes in a text column",
			query: `UPDATE messages SET subject = ? WHERE rowid = ?`,
			args:  []any{[]byte("license"), int64(id)},
			want:  "cannot store BLOB value in TEXT column messages.subject",
		},
		{
			name:  "boolean out of range",
			query: `UPDATE messages SET seen = 2 WHERE rowid = ?`,
			args:  []any{int64(id)},
			want:  "CHECK constraint failed: seen IN (0, 1)",
		},
	} {
		require.ErrorContains(t, exec(ctx, f, tt.query, tt.args...), tt.want, tt.name)
	}
}

func TestOpenPragmas(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)

	for name, pool := range map[string]interface {
		QueryRowContext(context.Context, string, ...any) *sql.Row
	}{"writer": sqlite.Writer(db), "reader": sqlite.Reader(db)} {
		var mode string
		require.NoError(t, pool.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode), name)
		require.Equal(t, "wal", mode, name)

		var foreignKeys, busyTimeout int
		require.NoError(t, pool.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&foreignKeys), name)
		require.Equal(t, 1, foreignKeys, name)
		require.NoError(t, pool.QueryRowContext(ctx, `PRAGMA busy_timeout`).Scan(&busyTimeout), name)
		require.Positive(t, busyTimeout, name)

		var journalSizeLimit, tempStore int
		require.NoError(t, pool.QueryRowContext(ctx, `PRAGMA journal_size_limit`).Scan(&journalSizeLimit), name)
		require.Equal(t, 32<<20, journalSizeLimit, name)
		require.NoError(t, pool.QueryRowContext(ctx, `PRAGMA temp_store`).Scan(&tempStore), name)
		require.Equal(t, 2, tempStore, "%s keeps temporary tables in memory", name)
	}

	var recursiveTriggers int
	require.NoError(t, sqlite.Writer(db).QueryRowContext(ctx, `PRAGMA recursive_triggers`).Scan(&recursiveTriggers))
	require.Equal(t, 1, recursiveTriggers, "a row that REPLACE deletes leaves the index")

	_, err := sqlite.Reader(db).ExecContext(ctx, `DELETE FROM accounts`)
	require.Error(t, err, "readers are read-only")
}

type closer struct {
	err error
}

func (c closer) Close() error {
	return c.err
}

func TestCloseAfter(t *testing.T) {
	openErr := errors.New("open readers: ping: disk I/O error")
	closeErr := errors.New("database is locked")

	err := sqlite.CloseAfter(openErr, "writer", closer{err: closeErr})
	require.ErrorIs(t, err, openErr)
	require.ErrorIs(t, err, closeErr)
	require.EqualError(t, err, "open readers: ping: disk I/O error\nclose writer: database is locked")

	require.Equal(t, openErr, sqlite.CloseAfter(openErr, "writer", closer{}))
}

func TestWithTxReportsFailedRollBack(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	failure := errors.New("failure")

	err := f.db.WithTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `COMMIT`)
		require.NoError(t, err)

		return failure
	})
	require.ErrorIs(t, err, failure)
	require.ErrorContains(t, err, "roll back transaction: ")

	require.NoError(t, f.db.WithTx(ctx, func(*sql.Tx) error { return nil }), "the writer is free again")
}

func TestWithTxRollsBackOnPanic(t *testing.T) {
	f := newFixture(t)

	require.PanicsWithValue(t, "boom", func() {
		_ = f.db.WithTx(t.Context(), func(tx *sql.Tx) error {
			_, err := tx.ExecContext(t.Context(), `DELETE FROM accounts`)
			require.NoError(t, err)

			panic("boom")
		})
	})

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	require.NoError(t, f.db.WithTx(ctx, func(*sql.Tx) error { return nil }), "the writer is free again")

	_, err := f.accounts.GetAccountByID(ctx, f.account.ID)
	require.NoError(t, err, "the panicking transaction wrote nothing")
}

func TestWithTxRollsBack(t *testing.T) {
	f := newFixture(t)
	other := testAccount("other@stint.dev")

	err := f.db.WithTx(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), `DELETE FROM accounts`)
		require.NoError(t, err)

		return domain.ErrAccountNotFound
	})
	require.ErrorIs(t, err, domain.ErrAccountNotFound)

	_, err = f.accounts.CreateAccount(t.Context(), other)
	require.NoError(t, err)

	accounts, err := f.accounts.ListAccounts(t.Context())
	require.NoError(t, err)
	require.Len(t, accounts, 2)
}
