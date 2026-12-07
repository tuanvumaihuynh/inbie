package sqlite_test

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
)

func testTime(minutes int) time.Time {
	return time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC).Add(time.Duration(minutes) * time.Minute)
}

func ftsMatches(t *testing.T, db *sqlite.DB, match string) []domain.MessageID {
	t.Helper()

	rows, err := sqlite.Writer(db).QueryContext(t.Context(), `SELECT rowid FROM messages_fts WHERE messages_fts MATCH ? ORDER BY rowid DESC`, match)
	require.NoError(t, err)
	defer rows.Close()

	var ids []domain.MessageID
	for rows.Next() {
		var id domain.MessageID
		require.NoError(t, rows.Scan(&id))
		ids = append(ids, id)
	}
	require.NoError(t, rows.Err())

	return ids
}

func requireIndexIntact(t *testing.T, db *sqlite.DB) {
	t.Helper()

	_, err := sqlite.Writer(db).ExecContext(t.Context(), `INSERT INTO messages_fts (messages_fts) VALUES ('integrity-check')`)
	require.NoError(t, err)

	var rows, indexed int
	require.NoError(t, sqlite.Writer(db).QueryRowContext(t.Context(), `SELECT count(*) FROM messages`).Scan(&rows))
	require.NoError(t, sqlite.Writer(db).QueryRowContext(t.Context(), `SELECT count(*) FROM messages_fts`).Scan(&indexed))
	require.Equal(t, rows, indexed, "one index row per message")
}

func TestCreateMessage(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	gmailID := int64(1789)
	messageID := "<a1@nordicstudio.co>"
	sentAt := testTime(-1)
	message := f.testMessage("License for MacBook", testTime(0))
	message.GmailMessageID = &gmailID
	message.MessageIDHeader = &messageID
	message.References = []string{"<a0@nordicstudio.co>", "<b0@stint.dev>"}
	message.SentAt = &sentAt
	message.Flags = domain.MessageFlags{Seen: true}
	message.HasAttachments = true
	message.LabelRoles = []domain.MailboxRole{domain.MailboxRoleInbox, domain.MailboxRoleAll}
	message.Addresses = append(message.Addresses,
		domain.Address{Kind: domain.AddressKindTo, Email: "Ops@Stint.dev", Name: "Ops"},
		domain.Address{Kind: domain.AddressKindDeliveredTo, Email: "hello@stint.dev"},
	)

	id := f.createMessage(t, message)
	require.Equal(t, firstID(t, testTime(0)), id)

	got, err := f.messages.GetMessageByID(ctx, id)
	require.NoError(t, err)

	want := message
	want.ID = id
	want.LabelRoles = []domain.MailboxRole{domain.MailboxRoleAll, domain.MailboxRoleInbox}
	want.Addresses = []domain.Address{
		{Kind: domain.AddressKindDeliveredTo, Email: "hello@stint.dev"},
		{Kind: domain.AddressKindFrom, Email: "lena@nordicstudio.co", Name: "Lena Hoffmann"},
		{Kind: domain.AddressKindTo, Email: "me@stint.dev"},
		{Kind: domain.AddressKindTo, Email: "ops@stint.dev", Name: "Ops"},
	}
	require.Equal(t, want, got)

	_, err = f.messages.CreateMessage(ctx, message)
	require.ErrorIs(t, err, domain.ErrMessageExists)

	orphan := f.testMessage("orphan", testTime(1))
	orphan.ThreadID = f.thread.ID + 1
	_, err = f.messages.CreateMessage(ctx, orphan)
	require.ErrorIs(t, err, domain.ErrThreadNotFound)

	noAccount := f.testMessage("no account", testTime(1))
	noAccount.AccountID = f.account.ID + 1
	_, err = f.messages.CreateMessage(ctx, noAccount)
	require.ErrorIs(t, err, domain.ErrAccountNotFound)

	_, err = f.messages.GetMessageByID(ctx, id+1)
	require.ErrorIs(t, err, domain.ErrMessageNotFound)
}

func firstID(t *testing.T, at time.Time) domain.MessageID {
	t.Helper()

	ids, ok := domain.MessageIDsAt(at)
	require.True(t, ok)

	return ids.First
}

func TestCreateMessageIDsInOneSecond(t *testing.T) {
	f := newFixture(t)

	at := testTime(0)
	first := firstID(t, at)

	var ids []domain.MessageID
	for i := range 300 {
		ids = append(ids, f.createMessage(t, f.testMessage("same second", at.Add(time.Duration(i)*time.Millisecond))))
	}

	for i, id := range ids {
		require.Equal(t, first+domain.MessageID(i), id)
		require.Equal(t, at, id.Time())
	}

	require.Less(t, ids[len(ids)-1], firstID(t, at.Add(time.Second)))
	require.Equal(t, firstID(t, at.Add(-time.Second)), f.createMessage(t, f.testMessage("older", at.Add(-time.Second))))
	require.Equal(t, firstID(t, at.Add(time.Second)), f.createMessage(t, f.testMessage("newer", at.Add(time.Second))))
}

func TestCreateMessageIDsFollowReceiveTime(t *testing.T) {
	f := newFixture(t)

	at := testTime(0)
	times := []time.Time{
		at.Add(time.Second),
		at.Add(500 * time.Millisecond),
		at,
		at.Add(-time.Second),
		at.Add(500 * time.Millisecond),
		at.Add(999 * time.Millisecond),
		at,
		time.Date(1960, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Unix(-1, 500_000_000),
		time.Unix(0, 0),
	}

	ids := map[domain.MessageID]time.Time{}
	for _, received := range times {
		id := f.createMessage(t, f.testMessage("out of order", received))
		require.NotContains(t, ids, id)
		require.Equal(t, received.Truncate(time.Second).UTC(), id.Time())
		ids[id] = received
	}

	for a, aTime := range ids {
		for b, bTime := range ids {
			if aTime.Truncate(time.Second).Before(bTime.Truncate(time.Second)) {
				require.Less(t, a, b, "mail received at %s sorts below mail received at %s", aTime, bTime)
			}
		}
	}

	require.Equal(t, firstID(t, at)+5, f.createMessage(t, f.testMessage("same second", at.Add(time.Millisecond))), "the sixth mail of a second")
}

func TestCreateMessageIDsAtTheEnds(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	first := f.createMessage(t, f.testMessage("first", domain.MinMessageTime))
	require.Equal(t, domain.MessageID(math.MinInt64), first)

	last := f.createMessage(t, f.testMessage("last", domain.MaxMessageTime))
	require.Equal(t, domain.MessageID(math.MaxInt64-domain.MessageIDsPerSecond+1), last)

	got, err := f.messages.GetMessageByID(ctx, last)
	require.NoError(t, err)
	require.Equal(t, domain.MaxMessageTime.Truncate(time.Millisecond), got.ReceivedAt)

	for _, received := range []time.Time{
		domain.MinMessageTime.Add(-time.Nanosecond),
		domain.MaxMessageTime.Add(time.Nanosecond),
		time.Date(300000, 1, 1, 0, 0, 0, 0, time.UTC),
	} {
		_, err := f.messages.CreateMessage(ctx, f.testMessage("out of range", received))
		require.ErrorIs(t, err, domain.ErrMessageTimeOutOfRange, received)
	}

	matches, err := f.search.SearchMessages(ctx, domain.SearchFilter{Limit: 10})
	require.NoError(t, err)
	require.Equal(t, []domain.MessageID{last, first}, matchIDs(matches))
}

func TestCreateMessageIDsFullSecond(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	at := testTime(0)
	ids, ok := domain.MessageIDsAt(at)
	require.True(t, ok)

	for range 256 {
		f.createMessage(t, f.testMessage("late in the second", at.Add(999*time.Millisecond)))
	}

	require.Equal(t, ids.First+512, func() domain.MessageID {
		var id domain.MessageID
		for range 257 {
			id = f.createMessage(t, f.testMessage("early in the second", at))
		}

		return id
	}(), "every millisecond of a second shares its IDs")

	insertMessageAt := func(id domain.MessageID) {
		t.Helper()

		require.NoError(t, exec(ctx, f, `INSERT INTO messages (rowid, account_id, thread_id, reference_ids, subject, from_text, to_text, received_at, size, seen, flagged, has_attachments)
VALUES (?, ?, ?, '', 'raw', '', '', ?, 0, 0, 0, 0)`, int64(id), int64(f.account.ID), int64(f.thread.ID), at.UnixMilli()))
	}

	insertMessageAt(ids.Last)
	require.Equal(t, ids.Last-1, f.createMessage(t, f.testMessage("a gap", at)), "a taken last ID leaves the gaps")

	require.NoError(t, exec(ctx, f, `DELETE FROM messages WHERE rowid < ?`, int64(ids.Last-1)))
	require.Equal(t, ids.Last-2, f.createMessage(t, f.testMessage("a gap", at)))
	require.Equal(t, ids.Last-3, f.createMessage(t, f.testMessage("a gap", at)))
}

func TestGetFreeMessageID(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	queries := gen.Queries{}

	// A second holds 2^20 IDs, too many to fill in a test, so the query that finds a
	// free one runs on a short range.
	for id := int64(100); id <= 110; id++ {
		require.NoError(t, exec(ctx, f, `INSERT INTO messages (rowid, account_id, thread_id, reference_ids, subject, from_text, to_text, received_at, size, seen, flagged, has_attachments)
VALUES (?, ?, ?, '', '', '', '', 0, 0, 0, 0, 0)`, id, int64(f.account.ID), int64(f.thread.ID)))
	}

	freeID := func(first, last int64) (int64, error) {
		return queries.MessageGetFreeIDBetween(ctx, sqlite.Writer(f.db), gen.MessageGetFreeIDBetweenParams{FirstID: first, LastID: last})
	}

	_, err := freeID(100, 110)
	require.ErrorIs(t, err, sql.ErrNoRows, "a full range has no free ID")

	id, err := freeID(99, 110)
	require.NoError(t, err)
	require.EqualValues(t, 99, id)

	require.NoError(t, exec(ctx, f, `DELETE FROM messages WHERE rowid IN (100, 104, 105)`))

	id, err = freeID(100, 110)
	require.NoError(t, err)
	require.EqualValues(t, 105, id, "the highest free ID")

	require.NoError(t, exec(ctx, f, `DELETE FROM messages WHERE rowid BETWEEN 101 AND 109`))

	id, err = freeID(100, 110)
	require.NoError(t, err)
	require.EqualValues(t, 109, id)
}

func TestCreateMessageConcurrently(t *testing.T) {
	f := newFixture(t)

	at := testTime(0)
	first := firstID(t, at)

	const n = 200
	ids := make(chan domain.MessageID, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			id, err := f.messages.CreateMessage(t.Context(), f.testMessage(fmt.Sprintf("message %d", i), at))
			assert.NoError(t, err)
			ids <- id
		})
	}
	wg.Wait()
	close(ids)

	var got []domain.MessageID
	for id := range ids {
		got = append(got, id)
	}
	slices.Sort(got)

	want := make([]domain.MessageID, n)
	for i := range want {
		want[i] = first + domain.MessageID(i)
	}
	require.Equal(t, want, got)
	requireIndexIntact(t, f.db)
}

func TestReferencesStayInOneAccount(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	mailboxes := sqlite.NewMailboxStore(f.db, gen.Queries{})

	otherID, err := f.accounts.CreateAccount(ctx, testAccount("other@stint.dev"))
	require.NoError(t, err)
	otherThreadID, err := f.messages.CreateThread(ctx, domain.Thread{AccountID: otherID})
	require.NoError(t, err)
	otherMailbox := createMailbox(t, mailboxes, domain.Mailbox{AccountID: otherID, Path: "INBOX"})
	mailbox := createMailbox(t, mailboxes, domain.Mailbox{AccountID: f.account.ID, Path: "INBOX"})

	crossed := f.testMessage("crossed", testTime(0))
	crossed.ThreadID = otherThreadID
	_, err = f.messages.CreateMessage(ctx, crossed)
	require.ErrorIs(t, err, domain.ErrThreadNotFound)

	id := f.createMessage(t, f.testMessage("mine", testTime(1)))
	require.ErrorIs(t, f.messages.AddLocation(ctx, domain.Location{MailboxID: otherMailbox.ID, UID: 1, MessageID: id}), domain.ErrMessageNotFound)
	require.ErrorIs(t, f.messages.AddLocation(ctx, domain.Location{MailboxID: mailbox.ID + 1, UID: 1, MessageID: id}), domain.ErrMailboxNotFound)
	require.ErrorIs(t, f.messages.AddLocation(ctx, domain.Location{MailboxID: mailbox.ID, UID: 1, MessageID: id + 1}), domain.ErrMessageNotFound)
	require.NoError(t, f.messages.AddLocation(ctx, domain.Location{MailboxID: mailbox.ID, UID: 1, MessageID: id}))

	for _, tt := range []struct {
		name  string
		query string
		args  []any
	}{
		{
			name:  "message in another account's thread",
			query: `UPDATE messages SET thread_id = ? WHERE rowid = ?`,
			args:  []any{int64(otherThreadID), int64(id)},
		},
		{
			name:  "location in another account's mailbox",
			query: `INSERT INTO locations (account_id, mailbox_id, uid, message_rowid) VALUES (?, ?, 2, ?)`,
			args:  []any{int64(f.account.ID), int64(otherMailbox.ID), int64(id)},
		},
		{
			name:  "location of another account's message",
			query: `INSERT INTO locations (account_id, mailbox_id, uid, message_rowid) VALUES (?, ?, 2, ?)`,
			args:  []any{int64(otherID), int64(otherMailbox.ID), int64(id)},
		},
	} {
		require.ErrorContains(t, exec(ctx, f, tt.query, tt.args...), "FOREIGN KEY constraint failed", tt.name)
	}

	require.NoError(t, f.accounts.DeleteAccount(ctx, otherID))

	gotID, err := f.messages.GetMessageIDByLocation(ctx, mailbox.ID, 1)
	require.NoError(t, err, "deleting another account keeps this account's mail")
	require.Equal(t, id, gotID)
}

func TestThreadStore(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	gmailThreadID := int64(1781234567890123456)
	thread := domain.Thread{AccountID: f.account.ID, GmailThreadID: &gmailThreadID}
	var err error
	thread.ID, err = f.messages.CreateThread(ctx, thread)
	require.NoError(t, err)
	require.NotEqual(t, f.thread.ID, thread.ID)

	got, err := f.messages.GetThreadByGmailID(ctx, f.account.ID, gmailThreadID)
	require.NoError(t, err)
	require.Equal(t, thread, got)

	_, err = f.messages.GetThreadByGmailID(ctx, f.account.ID, 1)
	require.ErrorIs(t, err, domain.ErrThreadNotFound)

	_, err = f.messages.CreateThread(ctx, domain.Thread{AccountID: f.account.ID + 1})
	require.ErrorIs(t, err, domain.ErrAccountNotFound)

	_, err = f.messages.CreateThread(ctx, domain.Thread{AccountID: f.account.ID, GmailThreadID: &gmailThreadID})
	require.ErrorIs(t, err, domain.ErrThreadExists)
}

func TestMessageBody(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	id := f.createMessage(t, f.testMessage("license", testTime(0)))

	_, err := f.messages.GetMessageBody(ctx, id)
	require.ErrorIs(t, err, domain.ErrMessageBodyNotFound)

	html := "<p>macbook</p>"
	body := domain.MessageBody{
		MessageID:   id,
		Text:        "macbook",
		Quoted:      "> earlier",
		Attachments: files(id, "invoice.pdf", "photo.jpg"),
		HTML:        &html,
	}
	require.NoError(t, f.messages.PutMessageBody(ctx, body))

	got, err := f.messages.GetMessageBody(ctx, id)
	require.NoError(t, err)
	require.Equal(t, body, got)

	require.ErrorIs(t, f.messages.PutMessageBody(ctx, domain.MessageBody{MessageID: id + 1}), domain.ErrMessageNotFound)

	require.NoError(t, f.messages.DeleteMessageBody(ctx, id))
	require.ErrorIs(t, f.messages.DeleteMessageBody(ctx, id), domain.ErrMessageBodyNotFound)
	require.ErrorIs(t, f.messages.DeleteMessageBody(ctx, id+1), domain.ErrMessageNotFound)

	_, err = f.messages.GetMessageBody(ctx, id+1)
	require.ErrorIs(t, err, domain.ErrMessageNotFound)
}

func TestMessageFlagsAndLabelRoles(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	id := f.createMessage(t, f.testMessage("license", testTime(0)))

	require.NoError(t, f.messages.UpdateMessageFlags(ctx, id, domain.MessageFlags{Seen: true, Flagged: true}))
	require.ErrorIs(t, f.messages.UpdateMessageFlags(ctx, id+1, domain.MessageFlags{}), domain.ErrMessageNotFound)

	require.NoError(t, f.messages.SetMessageLabelRoles(ctx, id, []domain.MailboxRole{domain.MailboxRoleTrash}))
	require.ErrorIs(t, f.messages.SetMessageLabelRoles(ctx, id+1, []domain.MailboxRole{domain.MailboxRoleTrash}), domain.ErrMessageNotFound)
	require.ErrorIs(t, f.messages.SetMessageLabelRoles(ctx, id+1, nil), domain.ErrMessageNotFound)

	got, err := f.messages.GetMessageByID(ctx, id)
	require.NoError(t, err)
	require.Equal(t, domain.MessageFlags{Seen: true, Flagged: true}, got.Flags)
	require.Equal(t, []domain.MailboxRole{domain.MailboxRoleTrash}, got.LabelRoles)

	require.Equal(t, []domain.MessageID{id}, ftsMatches(t, f.db, `"license"`), "flags leave the index alone")

	require.NoError(t, f.messages.DeleteMessage(ctx, id))
	require.ErrorIs(t, f.messages.DeleteMessage(ctx, id), domain.ErrMessageNotFound)
}

func TestIndexFollowsWrites(t *testing.T) {
	tests := []struct {
		name string
		// write changes the message with id, whose subject is oldsubject and body oldbody.
		write   func(ctx context.Context, f fixture, id domain.MessageID) error
		gone    []string
		present []string
	}{
		{
			name: "put body again",
			write: func(ctx context.Context, f fixture, id domain.MessageID) error {
				return f.messages.PutMessageBody(ctx, domain.MessageBody{MessageID: id, Text: "newbody"})
			},
			gone:    []string{"oldbody"},
			present: []string{"oldsubject", "newbody"},
		},
		{
			name: "update body",
			write: func(ctx context.Context, f fixture, id domain.MessageID) error {
				return exec(ctx, f, `UPDATE message_bodies SET text = 'newbody', attachments = 'newfile.pdf' WHERE message_rowid = ?`, id)
			},
			gone:    []string{"oldbody", "oldfile"},
			present: []string{"oldsubject", "newbody", "newfile"},
		},
		{
			name: "update or ignore body",
			write: func(ctx context.Context, f fixture, id domain.MessageID) error {
				return exec(ctx, f, `UPDATE OR IGNORE message_bodies SET text = 'newbody' WHERE message_rowid = ?`, id)
			},
			gone:    []string{"oldbody"},
			present: []string{"oldsubject", "newbody", "oldquote", "oldfile"},
		},
		{
			name: "insert or replace body",
			write: func(ctx context.Context, f fixture, id domain.MessageID) error {
				return exec(ctx, f, `INSERT OR REPLACE INTO message_bodies (message_rowid, text, quoted, attachments) VALUES (?, 'newbody', '', '')`, id)
			},
			gone:    []string{"oldbody", "oldquote", "oldfile"},
			present: []string{"oldsubject", "newbody"},
		},
		{
			name: "delete body",
			write: func(ctx context.Context, f fixture, id domain.MessageID) error {
				return f.messages.DeleteMessageBody(ctx, id)
			},
			gone:    []string{"oldbody", "oldquote", "oldfile"},
			present: []string{"oldsubject"},
		},
		{
			name: "update subject",
			write: func(ctx context.Context, f fixture, id domain.MessageID) error {
				return exec(ctx, f, `UPDATE messages SET subject = 'newsubject' WHERE rowid = ?`, id)
			},
			gone:    []string{"oldsubject"},
			present: []string{"newsubject", "oldbody", "oldquote", "oldfile"},
		},
		{
			name: "update or ignore subject",
			write: func(ctx context.Context, f fixture, id domain.MessageID) error {
				return exec(ctx, f, `UPDATE OR IGNORE messages SET subject = 'newsubject' WHERE rowid = ?`, id)
			},
			gone:    []string{"oldsubject"},
			present: []string{"newsubject", "oldbody"},
		},
		{
			name: "upsert message",
			write: func(ctx context.Context, f fixture, id domain.MessageID) error {
				return exec(ctx, f, `INSERT INTO messages (rowid, account_id, thread_id, reference_ids, subject, from_text, to_text, received_at, size, seen, flagged, has_attachments)
SELECT rowid, account_id, thread_id, reference_ids, 'newsubject', from_text, to_text, received_at, size, seen, flagged, has_attachments FROM messages WHERE rowid = ?1
ON CONFLICT (rowid) DO UPDATE SET subject = excluded.subject`, id)
			},
			gone:    []string{"oldsubject"},
			present: []string{"newsubject", "oldbody"},
		},
		{
			name: "same id",
			write: func(ctx context.Context, f fixture, id domain.MessageID) error {
				return exec(ctx, f, `UPDATE messages SET rowid = rowid, subject = 'newsubject' WHERE rowid = ?`, id)
			},
			gone:    []string{"oldsubject"},
			present: []string{"newsubject", "oldbody"},
		},
		{
			name: "update flags",
			write: func(ctx context.Context, f fixture, id domain.MessageID) error {
				return f.messages.UpdateMessageFlags(ctx, id, domain.MessageFlags{Seen: true})
			},
			present: []string{"oldsubject", "oldbody", "oldquote", "oldfile"},
		},
		{
			name: "delete message",
			write: func(ctx context.Context, f fixture, id domain.MessageID) error {
				return f.messages.DeleteMessage(ctx, id)
			},
			gone: []string{"oldsubject", "oldbody", "oldquote", "oldfile"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			ctx := t.Context()

			other := f.createMessage(t, f.testMessage("unrelated", testTime(-10)))
			id := f.createMessage(t, f.testMessage("oldsubject", testTime(0)))
			require.NoError(t, f.messages.PutMessageBody(ctx, domain.MessageBody{
				MessageID:   id,
				Text:        "oldbody",
				Quoted:      "oldquote",
				Attachments: files(id, "oldfile.pdf"),
			}))

			require.NoError(t, tt.write(ctx, f, id))

			for _, word := range tt.gone {
				require.Empty(t, ftsMatches(t, f.db, `"`+word+`"`), word)
			}

			for _, word := range tt.present {
				require.Equal(t, []domain.MessageID{id}, ftsMatches(t, f.db, `"`+word+`"`), word)
			}

			require.Equal(t, []domain.MessageID{other}, ftsMatches(t, f.db, `"unrelated"`))
			requireIndexIntact(t, f.db)
		})
	}
}

func TestMessageDeliveredToOnce(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	message := f.testMessage("twice", testTime(0))
	message.Addresses = append(message.Addresses,
		domain.Address{Kind: domain.AddressKindDeliveredTo, Email: "hello@stint.dev"},
		domain.Address{Kind: domain.AddressKindDeliveredTo, Email: "support@stint.dev"},
	)
	_, err := f.messages.CreateMessage(ctx, message)
	require.ErrorContains(t, err, "UNIQUE constraint failed")

	ids, err := f.search.SearchMessages(ctx, domain.SearchFilter{Anywhere: true, Limit: 10})
	require.NoError(t, err)
	require.Empty(t, ids, "nothing of the message is kept")

	message.Addresses = message.Addresses[:len(message.Addresses)-1]
	id := f.createMessage(t, message)

	err = exec(ctx, f, `INSERT INTO message_addresses (message_rowid, kind, position, email, name) VALUES (?, 'delivered_to', 1, 'support@stint.dev', '')`, id)
	require.ErrorContains(t, err, "UNIQUE constraint failed")
}

func TestMessageIDNeverChanges(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	id := f.createMessage(t, f.testMessage("license", testTime(0)))

	for _, query := range []string{
		`UPDATE messages SET rowid = rowid + 1 WHERE rowid = ?`,
		`UPDATE messages SET _rowid_ = _rowid_ + 1 WHERE rowid = ?`,
		`UPDATE messages SET oid = oid + 1 WHERE rowid = ?`,
		`UPDATE OR REPLACE messages SET rowid = rowid + 1, subject = 'moved' WHERE rowid = ?`,
		`UPDATE OR REPLACE messages SET _rowid_ = _rowid_ + 1, subject = 'moved' WHERE rowid = ?`,
		`UPDATE OR REPLACE messages SET oid = oid + 1, subject = 'moved' WHERE rowid = ?`,
		`INSERT INTO messages (rowid, account_id, thread_id, reference_ids, subject, from_text, to_text, received_at, size, seen, flagged, has_attachments)
SELECT rowid, account_id, thread_id, reference_ids, subject, from_text, to_text, received_at, size, seen, flagged, has_attachments FROM messages WHERE rowid = ?1
ON CONFLICT (rowid) DO UPDATE SET oid = excluded.rowid + 1`,
	} {
		require.ErrorContains(t, exec(ctx, f, query, id), "a message id never changes", query)
	}

	_, err := f.messages.GetMessageByID(ctx, id+1)
	require.ErrorIs(t, err, domain.ErrMessageNotFound)

	require.Equal(t, []domain.MessageID{id}, ftsMatches(t, f.db, `"license"`))
	requireIndexIntact(t, f.db)
}

func TestReplaceMessageKeepsIndex(t *testing.T) {
	for _, tt := range []struct {
		name string
		// moved is how far the replacing row's ID is from the replaced one.
		moved domain.MessageID
		// gmailID is the replacing row's Gmail ID; the replaced row has 25.
		gmailID int64
		body    bool
	}{
		{name: "same gmail id, new id", moved: 256, gmailID: 25},
		{name: "same gmail id, new id, with a body", moved: 256, gmailID: 25, body: true},
		{name: "same id, new gmail id", moved: 0, gmailID: 26},
		{name: "same id and gmail id, with a body", moved: 0, gmailID: 25, body: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			ctx := t.Context()

			message := f.testMessage("oldterm", testTime(0))
			gmailID := int64(25)
			message.GmailMessageID = &gmailID
			id := f.createMessage(t, message)
			if tt.body {
				require.NoError(t, f.messages.PutMessageBody(ctx, domain.MessageBody{MessageID: id, Text: "oldbody"}))
			}

			newID := id + tt.moved
			require.NoError(t, exec(ctx, f, `INSERT OR REPLACE INTO messages (
	rowid, account_id, thread_id, gmail_message_id, reference_ids,
	subject, from_text, to_text, received_at, size, seen, flagged, has_attachments
) VALUES (?, ?, ?, ?, '', 'newterm', '', '', 0, 0, 0, 0, 0)`, int64(newID), int64(f.account.ID), int64(f.thread.ID), tt.gmailID))

			require.Empty(t, ftsMatches(t, f.db, "oldterm"))
			require.Empty(t, ftsMatches(t, f.db, "oldbody"))
			require.Equal(t, []domain.MessageID{newID}, ftsMatches(t, f.db, "newterm"))
			requireIndexIntact(t, f.db)

			ids, err := f.search.SearchMessages(ctx, domain.SearchFilter{Words: []string{"oldterm"}, Anywhere: true, Limit: 10})
			require.NoError(t, err)
			require.Empty(t, ids)
		})
	}
}

func exec(ctx context.Context, f fixture, query string, args ...any) error {
	_, err := sqlite.Writer(f.db).ExecContext(ctx, query, args...)

	return err
}

func TestListThreadSummaries(t *testing.T) {
	f := newSyncFixture(t)
	ctx := t.Context()
	trashRole := domain.MailboxRoleTrash
	trash := createMailbox(t, f.mailboxes, domain.Mailbox{AccountID: f.account.ID, Path: "Trash", Role: &trashRole})

	other := domain.Thread{AccountID: f.account.ID}
	var err error
	other.ID, err = f.messages.CreateThread(ctx, other)
	require.NoError(t, err)

	first := f.testMessage("Invoice for December", testTime(0))
	first.Flags.Seen = true
	firstID := f.createMessage(t, first)
	require.NoError(t, f.messages.PutMessageBody(ctx, domain.MessageBody{
		MessageID: firstID,
		Text:      "  The license\n\tkey   for " + strings.Repeat("é", 300),
	}))

	reply := f.testMessage("Re: Invoice for December", testTime(1))
	reply.Addresses = []domain.Address{
		{Kind: domain.AddressKindFrom, Email: "me@stint.dev", Name: "Vux"},
		{Kind: domain.AddressKindFrom, Email: "second@stint.dev", Name: "Second sender"},
		{Kind: domain.AddressKindTo, Email: "lena@nordicstudio.co"},
	}
	reply.Flags = domain.MessageFlags{Seen: true, Flagged: true}
	replyID := f.createMessage(t, reply)
	require.NoError(t, f.messages.PutMessageBody(ctx, domain.MessageBody{MessageID: replyID, Text: "Thanks,\n got it."}))

	trashed := f.testMessage("Re: Invoice for December", testTime(2))
	trashed.Addresses = []domain.Address{{Kind: domain.AddressKindFrom, Email: "spam@example.com"}}
	trashed.LabelRoles = nil
	trashed.HasAttachments = true
	trashedID := f.createMessage(t, trashed)
	require.NoError(t, f.messages.AddLocation(ctx, domain.Location{MailboxID: trash.ID, UID: 1, MessageID: trashedID}))

	lone := f.testMessage("Lunch", testTime(3))
	lone.ThreadID = other.ID
	loneID := f.createMessage(t, lone)

	summaries, err := f.messages.ListThreadSummaries(ctx, []domain.MessageID{loneID, replyID, 12345}, domain.TrashScopeOutside)
	require.NoError(t, err)
	require.Len(t, summaries, 2, "a message that is gone is left out")

	assert.Equal(t, domain.ThreadSummary{
		ID:           other.ID,
		AccountID:    f.account.ID,
		MessageID:    loneID,
		Subject:      "Lunch",
		Snippet:      "",
		ReceivedAt:   testTime(3),
		Participants: []domain.Address{{Kind: domain.AddressKindFrom, Email: "lena@nordicstudio.co", Name: "Lena Hoffmann"}},
		MessageCount: 1,
		Unread:       true,
	}, summaries[0])

	assert.Equal(t, domain.ThreadSummary{
		ID:         f.thread.ID,
		AccountID:  f.account.ID,
		MessageID:  replyID,
		Subject:    "Re: Invoice for December",
		Snippet:    "Thanks, got it.",
		ReceivedAt: testTime(1),
		Participants: []domain.Address{
			{Kind: domain.AddressKindFrom, Email: "lena@nordicstudio.co", Name: "Lena Hoffmann"},
			{Kind: domain.AddressKindFrom, Email: "me@stint.dev", Name: "Vux"},
		},
		MessageCount: 2,
		Flagged:      true,
	}, summaries[1], "the trashed message does not count")

	summaries, err = f.messages.ListThreadSummaries(ctx, []domain.MessageID{trashedID}, domain.TrashScopeOnly)
	require.NoError(t, err)
	require.Len(t, summaries, 1)
	assert.Equal(t, 1, summaries[0].MessageCount)
	assert.True(t, summaries[0].Unread)
	assert.True(t, summaries[0].HasAttachments)
	assert.Equal(t, []domain.Address{{Kind: domain.AddressKindFrom, Email: "spam@example.com"}}, summaries[0].Participants)

	summaries, err = f.messages.ListThreadSummaries(ctx, []domain.MessageID{firstID}, domain.TrashScopeAll)
	require.NoError(t, err)
	require.Len(t, summaries, 1)
	assert.Equal(t, 3, summaries[0].MessageCount)
	assert.Len(t, summaries[0].Participants, 3)
	assert.Equal(t, "The license key for "+strings.Repeat("é", 200-len("The license key for ")), summaries[0].Snippet)

	summaries, err = f.messages.ListThreadSummaries(ctx, nil, domain.TrashScopeOutside)
	require.NoError(t, err)
	assert.Empty(t, summaries)
}

func TestListThreadMessages(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	first := f.testMessage("Invoice", testTime(0))
	first.Addresses = append(first.Addresses, domain.Address{Kind: domain.AddressKindCc, Email: "ops@stint.dev", Name: "Ops"})
	firstID := f.createMessage(t, first)
	html := "<p>Hi</p>"
	require.NoError(t, f.messages.PutMessageBody(ctx, domain.MessageBody{
		MessageID:   firstID,
		Text:        "Hi",
		Attachments: files(firstID, "a.pdf", "b.png"),
		HTML:        &html,
	}))

	replyID := f.createMessage(t, f.testMessage("Re: Invoice", testTime(1)))

	messages, err := f.messages.ListThreadMessages(ctx, f.thread.ID)
	require.NoError(t, err)
	require.Len(t, messages, 2)

	assert.Equal(t, firstID, messages[0].Message.ID)
	assert.Equal(t, "Invoice", messages[0].Message.Subject)
	assert.ElementsMatch(t, first.Addresses, messages[0].Message.Addresses)
	require.NotNil(t, messages[0].Body)
	assert.Equal(t, domain.MessageBody{MessageID: firstID, Text: "Hi", Attachments: files(firstID, "a.pdf", "b.png"), HTML: &html}, *messages[0].Body)

	assert.Equal(t, replyID, messages[1].Message.ID)
	assert.Nil(t, messages[1].Body)

	_, err = f.messages.ListThreadMessages(ctx, f.thread.ID+100)
	require.ErrorIs(t, err, domain.ErrThreadNotFound)

	empty := domain.Thread{AccountID: f.account.ID}
	empty.ID, err = f.messages.CreateThread(ctx, empty)
	require.NoError(t, err)

	messages, err = f.messages.ListThreadMessages(ctx, empty.ID)
	require.NoError(t, err)
	assert.Empty(t, messages)
}

func TestListContactsByPrefix(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	add := func(minutes int, addresses ...domain.Address) {
		message := f.testMessage("contacts", testTime(minutes))
		message.Addresses = addresses
		f.createMessage(t, message)
	}
	add(0, domain.Address{Kind: domain.AddressKindFrom, Email: "lena@nordicstudio.co", Name: "Lena"})
	add(1, domain.Address{Kind: domain.AddressKindFrom, Email: "lena@nordicstudio.co", Name: "Lena Hoffmann"},
		domain.Address{Kind: domain.AddressKindTo, Email: "leo@stint.dev"})
	add(2, domain.Address{Kind: domain.AddressKindFrom, Email: "lena@nordicstudio.co"},
		domain.Address{Kind: domain.AddressKindCc, Email: "Leo@stint.dev", Name: "Leo"},
		domain.Address{Kind: domain.AddressKindDeliveredTo, Email: "lex@stint.dev"})
	add(3, domain.Address{Kind: domain.AddressKindFrom, Email: "mai@stint.dev", Name: "Mai"})

	contacts, err := f.messages.ListContactsByPrefix(ctx, "LE", 5)
	require.NoError(t, err)
	assert.Equal(t, []domain.Contact{
		{Email: "lena@nordicstudio.co", Name: "Lena Hoffmann"},
		{Email: "leo@stint.dev", Name: "Leo"},
	}, contacts, "most used first, with the latest name; the receiving address is not a contact")

	contacts, err = f.messages.ListContactsByPrefix(ctx, "le", 1)
	require.NoError(t, err)
	assert.Len(t, contacts, 1)

	contacts, err = f.messages.ListContactsByPrefix(ctx, "zz", 5)
	require.NoError(t, err)
	assert.Empty(t, contacts)

	contacts, err = f.messages.ListContactsByPrefix(ctx, "", 5)
	require.NoError(t, err)
	assert.Empty(t, contacts)
}

func TestListLocationsWithoutBodyByUIDs(t *testing.T) {
	f := newSyncFixture(t)
	ctx := t.Context()

	other := domain.Thread{AccountID: f.account.ID}
	var err error
	other.ID, err = f.messages.CreateThread(ctx, other)
	require.NoError(t, err)

	var ids []domain.MessageID
	for i := range 3 {
		message := f.testMessage("located", testTime(i))
		if i == 2 {
			message.ThreadID = other.ID
		}

		id := f.createMessage(t, message)
		require.NoError(t, f.messages.AddLocation(ctx, domain.Location{MailboxID: f.inbox.ID, UID: int64(i) + 10, MessageID: id}))
		ids = append(ids, id)
	}
	require.NoError(t, f.messages.PutMessageBody(ctx, domain.MessageBody{MessageID: ids[1], Text: "fetched"}))

	locations, err := f.messages.ListLocationsWithoutBodyByUIDs(ctx, f.inbox.ID, []int64{10, 11, 12, 99})
	require.NoError(t, err)
	assert.Equal(t, []domain.Location{
		{MailboxID: f.inbox.ID, UID: 12, MessageID: ids[2]},
		{MailboxID: f.inbox.ID, UID: 10, MessageID: ids[0]},
	}, locations)

	locations, err = f.messages.ListLocationsWithoutBodyByUIDs(ctx, f.archive.ID, []int64{10})
	require.NoError(t, err)
	assert.Empty(t, locations)

	threads, err := f.messages.ListThreadIDsByMessageIDs(ctx, ids)
	require.NoError(t, err)
	assert.Equal(t, []domain.ThreadID{f.thread.ID, other.ID}, threads)

	threads, err = f.messages.ListThreadIDsByMessageIDs(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, threads)
}

func TestReceivedAddresses(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	second := testAccount("ana@app1.com")
	var err error
	second.ID, err = f.accounts.CreateAccount(ctx, second)
	require.NoError(t, err)

	secondThread := domain.Thread{AccountID: second.ID}
	secondThread.ID, err = f.messages.CreateThread(ctx, secondThread)
	require.NoError(t, err)

	sentRole := domain.MailboxRoleSent
	sentBox := createMailbox(t, sqlite.NewMailboxStore(f.db, gen.Queries{}), domain.Mailbox{AccountID: f.account.ID, Path: "Sent", Role: &sentRole})

	create := func(account domain.Account, thread domain.Thread, minutes int, deliveredTo string, roles ...domain.MailboxRole) domain.MessageID {
		message := f.testMessage("hello", testTime(minutes))
		message.AccountID, message.ThreadID, message.LabelRoles = account.ID, thread.ID, roles
		message.Addresses = append(message.Addresses, domain.Address{Kind: domain.AddressKindDeliveredTo, Email: deliveredTo})

		return f.createMessage(t, message)
	}
	inbox := domain.MailboxRoleInbox
	create(f.account, f.thread, 0, "hello@app1.com", inbox)
	create(f.account, f.thread, 1, "x@app2.com", inbox)
	create(f.account, f.thread, 2, "hello@app1.com")
	create(second, secondThread, 3, "hello@app1.com", inbox)
	create(f.account, f.thread, 4, "hello@app1.com", domain.MailboxRoleSent)
	inSentBox := create(f.account, f.thread, 5, "hello@app1.com")
	require.NoError(t, f.messages.AddLocation(ctx, domain.Location{MailboxID: sentBox.ID, UID: 1, MessageID: inSentBox}))

	addresses, err := f.messages.ListReceivedAddresses(ctx, 10)
	require.NoError(t, err)
	assert.Equal(t, []domain.ReceivedAddress{
		{Email: "hello@app1.com", MessageCount: 3, LastReceivedAt: testTime(3)},
		{Email: "x@app2.com", MessageCount: 1, LastReceivedAt: testTime(1)},
	}, addresses, "sent mail does not count, by label or by mailbox")

	addresses, err = f.messages.ListReceivedAddresses(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, []string{"hello@app1.com"}, []string{addresses[0].Email})
	assert.Len(t, addresses, 1)

	account, err := f.messages.GetLatestReceivingAccountID(ctx, " Hello@App1.com ")
	require.NoError(t, err)
	assert.Equal(t, second.ID, account, "the newest received mail decides, not sent mail")

	account, err = f.messages.GetLatestReceivingAccountID(ctx, "x@app2.com")
	require.NoError(t, err)
	assert.Equal(t, f.account.ID, account)

	_, err = f.messages.GetLatestReceivingAccountID(ctx, "nobody@app2.com")
	require.ErrorIs(t, err, domain.ErrNoMailReceivedAt)
}

func TestGetAttachment(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	id := f.createMessage(t, f.testMessage("Brand", testTime(0)))
	logo := domain.Attachment{
		MessageID: id,
		Part:      "1.2",
		Name:      "logo.png",
		MIMEType:  "image/png",
		Size:      2048,
		ContentID: new("logo@stint.dev"),
		Inline:    true,
	}
	body := domain.MessageBody{MessageID: id, Text: "Hi", Attachments: append([]domain.Attachment{logo}, files(id, "plan.pdf")...)}
	require.NoError(t, f.messages.PutMessageBody(ctx, body))

	got, err := f.messages.GetAttachment(ctx, id, "2")
	require.NoError(t, err)
	assert.Equal(t, files(id, "plan.pdf")[0], got)

	got, err = f.messages.GetAttachmentByContentID(ctx, id, "logo@stint.dev")
	require.NoError(t, err)
	assert.Equal(t, logo, got)

	_, err = f.messages.GetAttachment(ctx, id, "3")
	require.ErrorIs(t, err, domain.ErrAttachmentNotFound)
	_, err = f.messages.GetAttachmentByContentID(ctx, id, "missing@stint.dev")
	require.ErrorIs(t, err, domain.ErrAttachmentNotFound)

	ids, err := f.search.SearchMessages(ctx, domain.SearchFilter{Words: []string{"plan"}, Limit: 10})
	require.NoError(t, err)
	assert.Len(t, ids, 1, "file names stay searchable")

	ids, err = f.search.SearchMessages(ctx, domain.SearchFilter{Words: []string{"logo.png"}, Limit: 10})
	require.NoError(t, err)
	assert.Empty(t, ids, "an inline image is not a file")

	// A new body replaces the attachments.
	require.NoError(t, f.messages.PutMessageBody(ctx, domain.MessageBody{MessageID: id, Text: "Hi"}))
	_, err = f.messages.GetAttachment(ctx, id, "2")
	require.ErrorIs(t, err, domain.ErrAttachmentNotFound)
}
