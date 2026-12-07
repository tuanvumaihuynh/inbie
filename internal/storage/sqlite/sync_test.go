package sqlite_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
)

type syncFixture struct {
	fixture
	mailboxes *sqlite.MailboxStore
	inbox     domain.Mailbox
	archive   domain.Mailbox
}

func newSyncFixture(t *testing.T) syncFixture {
	t.Helper()

	f := syncFixture{fixture: newFixture(t)}
	f.mailboxes = sqlite.NewMailboxStore(f.db, gen.Queries{})
	inbox, all := domain.MailboxRoleInbox, domain.MailboxRoleAll
	f.inbox = createMailbox(t, f.mailboxes, domain.Mailbox{AccountID: f.account.ID, Path: "INBOX", Role: &inbox, UIDValidity: 1, UIDNext: 1})
	f.archive = createMailbox(t, f.mailboxes, domain.Mailbox{AccountID: f.account.ID, Path: "All", Role: &all, UIDValidity: 1, UIDNext: 1})

	return f
}

func ptr[T any](v T) *T {
	return &v
}

func (f syncFixture) located(uid int64, subject, messageID string, refs ...string) domain.LocatedMessage {
	m := f.testMessage(subject, testTime(int(uid)))
	m.ThreadID = 0
	m.LabelRoles = nil
	if messageID != "" {
		m.MessageIDHeader = ptr(messageID)
	}

	if len(refs) > 0 {
		m.References = refs
		m.InReplyTo = ptr(refs[len(refs)-1])
	}

	return domain.LocatedMessage{Message: m, UID: uid}
}

func (f syncFixture) messageAt(t *testing.T, mailbox domain.Mailbox, uid int64) domain.Message {
	t.Helper()

	id, err := f.messages.GetMessageIDByLocation(t.Context(), mailbox.ID, uid)
	require.NoError(t, err)

	m, err := f.messages.GetMessageByID(t.Context(), id)
	require.NoError(t, err)

	return m
}

func TestSaveMailboxMessages(t *testing.T) {
	f := newSyncFixture(t)

	state := f.inbox
	state.UIDNext = 3
	state.OldestSyncedUID = ptr(int64(1))
	threads, err := f.messages.SaveMailboxMessages(t.Context(), state, []domain.LocatedMessage{
		f.located(2, "Invoice paid", "b@x"),
		f.located(1, "Invoice", "a@x"),
	})
	require.NoError(t, err)
	assert.Len(t, threads, 2)

	mailboxes, err := f.mailboxes.ListMailboxesByAccount(t.Context(), f.account.ID)
	require.NoError(t, err)
	assert.Equal(t, state, mailboxes[1], "the sync state is saved with the batch")

	got := f.messageAt(t, f.inbox, 2)
	assert.Equal(t, "Invoice paid", got.Subject)
	assert.Equal(t, testTime(2), got.ReceivedAt)
	assert.Equal(t, f.account.ID, got.AccountID)

	again, err := f.messages.SaveMailboxMessages(t.Context(), state, []domain.LocatedMessage{f.located(2, "Twice", "b@x")})
	require.NoError(t, err)
	assert.Empty(t, again, "a UID the mailbox holds is skipped")
	assert.Equal(t, "Invoice paid", f.messageAt(t, f.inbox, 2).Subject)

	n, err := f.messages.CountLocations(t.Context(), f.inbox.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(2), n)

	uids, err := f.messages.ListLocationUIDs(t.Context(), f.inbox.ID)
	require.NoError(t, err)
	assert.Equal(t, []int64{1, 2}, uids)

	_, err = f.messages.SaveMailboxMessages(t.Context(), domain.Mailbox{ID: 999, AccountID: f.account.ID}, nil)
	require.ErrorIs(t, err, domain.ErrMailboxNotFound)
}

func TestSaveMailboxMessagesThreadsByReferences(t *testing.T) {
	f := newSyncFixture(t)

	// Newest first, as the first sync fetches: replies arrive before what they answer.
	_, err := f.messages.SaveMailboxMessages(t.Context(), f.inbox, []domain.LocatedMessage{
		f.located(4, "Re: Re: Plan", "c@x", "a@x", "b@x"),
		f.located(3, "Other", "z@x"),
	})
	require.NoError(t, err)

	_, err = f.messages.SaveMailboxMessages(t.Context(), f.inbox, []domain.LocatedMessage{
		f.located(2, "Re: Plan", "b@x", "a@x"),
		f.located(1, "Plan", "a@x"),
	})
	require.NoError(t, err)

	thread := f.messageAt(t, f.inbox, 4).ThreadID
	assert.Equal(t, thread, f.messageAt(t, f.inbox, 2).ThreadID)
	assert.Equal(t, thread, f.messageAt(t, f.inbox, 1).ThreadID)
	assert.NotEqual(t, thread, f.messageAt(t, f.inbox, 3).ThreadID)
}

func TestSaveMailboxMessagesMergesThreads(t *testing.T) {
	f := newSyncFixture(t)

	// Two replies to a message not seen yet, one naming only its parent.
	_, err := f.messages.SaveMailboxMessages(t.Context(), f.inbox, []domain.LocatedMessage{
		f.located(3, "Re: Plan", "c@x", "b@x"),
		f.located(1, "Plan", "a@x"),
	})
	require.NoError(t, err)

	first, second := f.messageAt(t, f.inbox, 3).ThreadID, f.messageAt(t, f.inbox, 1).ThreadID
	require.NotEqual(t, first, second)

	threads, err := f.messages.SaveMailboxMessages(t.Context(), f.inbox, []domain.LocatedMessage{
		f.located(2, "Re: Plan", "b@x", "a@x"),
	})
	require.NoError(t, err)

	merged := min(first, second)
	assert.ElementsMatch(t, []domain.ThreadID{first, second}, threads)
	for _, uid := range []int64{1, 2, 3} {
		assert.Equal(t, merged, f.messageAt(t, f.inbox, uid).ThreadID, uid)
	}

	_, err = f.messages.GetThreadByID(t.Context(), max(first, second))
	require.ErrorIs(t, err, domain.ErrThreadNotFound)
}

func TestSaveMailboxMessagesGmail(t *testing.T) {
	f := newSyncFixture(t)
	trash := domain.MailboxRoleTrash
	trashBox := createMailbox(t, f.mailboxes, domain.Mailbox{AccountID: f.account.ID, Path: "Trash", Role: &trash, UIDValidity: 1, UIDNext: 1})

	gmail := func(uid, msgID, thrID int64, roles ...domain.MailboxRole) domain.LocatedMessage {
		m := f.located(uid, "Gmail", "")
		m.Message.GmailMessageID = ptr(msgID)
		m.Message.LabelRoles = roles
		m.GmailThreadID = ptr(thrID)

		return m
	}

	_, err := f.messages.SaveMailboxMessages(t.Context(), f.archive, []domain.LocatedMessage{
		gmail(10, 100, 7, domain.MailboxRoleInbox),
		gmail(11, 101, 7, domain.MailboxRoleSent),
	})
	require.NoError(t, err)

	first := f.messageAt(t, f.archive, 10)
	assert.Equal(t, first.ThreadID, f.messageAt(t, f.archive, 11).ThreadID, "one Gmail thread ID, one thread")
	assert.Equal(t, []domain.MailboxRole{domain.MailboxRoleInbox}, first.LabelRoles)

	thread, err := f.messages.GetThreadByID(t.Context(), first.ThreadID)
	require.NoError(t, err)
	assert.Equal(t, ptr(int64(7)), thread.GmailThreadID)

	require.NoError(t, f.messages.PutMessageBody(t.Context(), domain.MessageBody{MessageID: first.ID, Text: "kept"}))

	// The message moves to the trash: it appears there before it leaves All Mail.
	moved := gmail(3, 100, 7)
	moved.Message.Flags.Seen = true
	threads, err := f.messages.SaveMailboxMessages(t.Context(), trashBox, []domain.LocatedMessage{moved})
	require.NoError(t, err)
	assert.Equal(t, []domain.ThreadID{first.ThreadID}, threads)

	inTrash := f.messageAt(t, trashBox, 3)
	assert.Equal(t, first.ID, inTrash.ID, "the same row")
	assert.True(t, inTrash.Flags.Seen)
	assert.Empty(t, inTrash.LabelRoles)

	threads, err = f.messages.DeleteLocations(t.Context(), f.archive.ID, []int64{10, 99})
	require.NoError(t, err)
	assert.Equal(t, []domain.ThreadID{first.ThreadID}, threads)

	deleted, err := f.messages.DeleteMessagesWithoutLocation(t.Context(), f.account.ID)
	require.NoError(t, err)
	assert.Empty(t, deleted.Threads, "the moved message still has a location")
	assert.Empty(t, deleted.Messages)

	body, err := f.messages.GetMessageBody(t.Context(), first.ID)
	require.NoError(t, err)
	assert.Equal(t, "kept", body.Text)
}

func TestUpdateMessageStates(t *testing.T) {
	f := newSyncFixture(t)

	_, err := f.messages.SaveMailboxMessages(t.Context(), f.inbox, []domain.LocatedMessage{
		f.located(1, "One", "a@x"),
		f.located(2, "Two", "b@x"),
	})
	require.NoError(t, err)

	one, two := f.messageAt(t, f.inbox, 1), f.messageAt(t, f.inbox, 2)

	threads, err := f.messages.UpdateMessageStates(t.Context(), f.inbox.ID, []domain.MessageState{
		{UID: 1, Flags: domain.MessageFlags{Seen: true}},
		{UID: 2},
		{UID: 3, Flags: domain.MessageFlags{Flagged: true}},
	})
	require.NoError(t, err)
	assert.Equal(t, []domain.ThreadID{one.ThreadID}, threads, "only what changed")
	assert.Equal(t, domain.MessageFlags{Seen: true}, f.messageAt(t, f.inbox, 1).Flags)

	threads, err = f.messages.UpdateMessageStates(t.Context(), f.inbox.ID, []domain.MessageState{
		{UID: 2, LabelRoles: []domain.MailboxRole{domain.MailboxRoleSent, domain.MailboxRoleInbox, domain.MailboxRoleSent}},
	})
	require.NoError(t, err)
	assert.Equal(t, []domain.ThreadID{two.ThreadID}, threads)
	assert.Equal(t, []domain.MailboxRole{domain.MailboxRoleInbox, domain.MailboxRoleSent}, f.messageAt(t, f.inbox, 2).LabelRoles)

	threads, err = f.messages.UpdateMessageStates(t.Context(), f.inbox.ID, []domain.MessageState{
		{UID: 2, LabelRoles: []domain.MailboxRole{domain.MailboxRoleInbox, domain.MailboxRoleSent}},
	})
	require.NoError(t, err)
	assert.Empty(t, threads)
}

func TestDeleteLocationsAndOrphans(t *testing.T) {
	f := newSyncFixture(t)

	_, err := f.messages.SaveMailboxMessages(t.Context(), f.inbox, []domain.LocatedMessage{
		f.located(1, "One", "a@x"),
		f.located(2, "Two", "b@x", "a@x"),
		f.located(3, "Three", "c@x"),
	})
	require.NoError(t, err)

	one, two, three := f.messageAt(t, f.inbox, 1), f.messageAt(t, f.inbox, 2), f.messageAt(t, f.inbox, 3)

	threads, err := f.messages.DeleteLocations(t.Context(), f.inbox.ID, []int64{2, 3})
	require.NoError(t, err)
	assert.ElementsMatch(t, []domain.ThreadID{one.ThreadID, three.ThreadID}, threads)

	deleted, err := f.messages.DeleteMessagesWithoutLocation(t.Context(), f.account.ID)
	require.NoError(t, err)
	assert.ElementsMatch(t, []domain.ThreadID{one.ThreadID, three.ThreadID}, deleted.Threads)
	assert.Equal(t, []domain.MessageID{two.ID, three.ID}, deleted.Messages)

	_, err = f.messages.GetMessageByID(t.Context(), two.ID)
	require.ErrorIs(t, err, domain.ErrMessageNotFound)

	_, err = f.messages.GetThreadByID(t.Context(), three.ThreadID)
	require.ErrorIs(t, err, domain.ErrThreadNotFound, "an empty thread goes")

	_, err = f.messages.GetThreadByID(t.Context(), one.ThreadID)
	require.NoError(t, err, "a thread with mail left stays")

	assert.Empty(t, ftsMatches(t, f.db, "Three"))
}

func TestResetMailbox(t *testing.T) {
	f := newSyncFixture(t)

	_, err := f.messages.SaveMailboxMessages(t.Context(), f.inbox, []domain.LocatedMessage{f.located(1, "One", "a@x")})
	require.NoError(t, err)

	reset := f.inbox
	reset.UIDValidity = 2
	reset.UIDNext = 40
	require.NoError(t, f.mailboxes.ResetMailbox(t.Context(), reset))

	n, err := f.messages.CountLocations(t.Context(), f.inbox.ID)
	require.NoError(t, err)
	assert.Zero(t, n)

	mailboxes, err := f.mailboxes.ListMailboxesByAccount(t.Context(), f.account.ID)
	require.NoError(t, err)
	assert.Equal(t, reset, mailboxes[1])

	require.ErrorIs(t, f.mailboxes.ResetMailbox(t.Context(), domain.Mailbox{ID: 999}), domain.ErrMailboxNotFound)
}

func TestListMessagesWithoutBody(t *testing.T) {
	f := newSyncFixture(t)

	_, err := f.messages.SaveMailboxMessages(t.Context(), f.inbox, []domain.LocatedMessage{
		f.located(1, "One", "a@x"),
		f.located(2, "Two", "b@x", "a@x"),
		f.located(3, "Three", "c@x"),
	})
	require.NoError(t, err)

	one, two, three := f.messageAt(t, f.inbox, 1), f.messageAt(t, f.inbox, 2), f.messageAt(t, f.inbox, 3)
	require.NoError(t, f.messages.PutMessageBody(t.Context(), domain.MessageBody{MessageID: two.ID, Text: "twelve bytes", HTML: ptr("<p>x</p>")}))

	n, err := f.messages.CountMessagesWithoutBody(t.Context(), f.account.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(2), n)

	locations, err := f.messages.ListMessagesWithoutBody(t.Context(), domain.MissingBodyFilter{AccountID: f.account.ID, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, []domain.Location{
		{MailboxID: f.inbox.ID, UID: 3, MessageID: three.ID},
		{MailboxID: f.inbox.ID, UID: 1, MessageID: one.ID},
	}, locations)

	locations, err = f.messages.ListMessagesWithoutBody(t.Context(), domain.MissingBodyFilter{AccountID: f.account.ID, Before: &three.ID, Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, []domain.Location{{MailboxID: f.inbox.ID, UID: 1, MessageID: one.ID}}, locations)

	locations, err = f.messages.ListThreadMessagesWithoutBody(t.Context(), one.ThreadID)
	require.NoError(t, err)
	assert.Equal(t, []domain.Location{{MailboxID: f.inbox.ID, UID: 1, MessageID: one.ID}}, locations)

	size, err := f.messages.GetMessageBodiesSize(t.Context())
	require.NoError(t, err)
	assert.Equal(t, int64(len("twelve bytes")+len("<p>x</p>")), size)
}
