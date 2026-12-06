package sqlite_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
)

type changeFixture struct {
	fixture
	mailboxes *sqlite.MailboxStore
	boxes     map[domain.MailboxRole]domain.Mailbox
}

// newChangeFixture makes an account with a mailbox for each role.
func newChangeFixture(t *testing.T, roles ...domain.MailboxRole) changeFixture {
	t.Helper()

	f := changeFixture{fixture: newFixture(t), boxes: map[domain.MailboxRole]domain.Mailbox{}}
	f.mailboxes = sqlite.NewMailboxStore(f.db, gen.Queries{})
	for _, role := range roles {
		f.boxes[role] = createMailbox(t, f.mailboxes, domain.Mailbox{
			AccountID:   f.account.ID,
			Path:        string(role),
			Role:        new(role),
			UIDValidity: 1,
			UIDNext:     1,
		})
	}

	return f
}

// add stores a message of the fixture's thread at uid in the mailbox with role, with
// the label roles given.
func (f changeFixture) add(t *testing.T, role domain.MailboxRole, uid int64, labels ...domain.MailboxRole) domain.MessageID {
	t.Helper()

	m := f.testMessage("Invoice", testTime(int(uid)))
	m.LabelRoles = labels
	id := f.createMessage(t, m)
	require.NoError(t, f.messages.AddLocation(t.Context(), domain.Location{MailboxID: f.boxes[role].ID, UID: uid, MessageID: id}))

	return id
}

func (f changeFixture) message(t *testing.T, id domain.MessageID) domain.Message {
	t.Helper()

	m, err := f.messages.GetMessageByID(t.Context(), id)
	require.NoError(t, err)

	return m
}

func (f changeFixture) locations(t *testing.T, id domain.MessageID) []domain.Location {
	t.Helper()

	locations, err := f.messages.ListMessageLocations(t.Context(), id)
	require.NoError(t, err)

	return locations
}

func (f changeFixture) pending(t *testing.T) []domain.PendingChange {
	t.Helper()

	changes, err := f.messages.ListPendingChanges(t.Context(), f.account.ID)
	require.NoError(t, err)

	return changes
}

func TestSetThreadsSeenAndFlagged(t *testing.T) {
	f := newChangeFixture(t, domain.MailboxRoleInbox, domain.MailboxRoleSent)
	first := f.add(t, domain.MailboxRoleInbox, 1)
	newest := f.add(t, domain.MailboxRoleInbox, 2)
	reply := f.add(t, domain.MailboxRoleSent, 3)

	change, err := f.messages.SetThreadsSeen(t.Context(), []domain.ThreadID{f.thread.ID}, true)
	require.NoError(t, err)
	assert.Equal(t, []domain.ThreadID{f.thread.ID}, change.Threads)
	assert.Equal(t, []domain.AccountID{f.account.ID}, change.Accounts)
	for _, id := range []domain.MessageID{first, newest, reply} {
		assert.True(t, f.message(t, id).Flags.Seen)
	}

	assert.Len(t, f.pending(t), 3)

	// Unread marks the newest received message, not the newer reply.
	_, err = f.messages.SetThreadsSeen(t.Context(), []domain.ThreadID{f.thread.ID}, false)
	require.NoError(t, err)
	assert.True(t, f.message(t, first).Flags.Seen)
	assert.False(t, f.message(t, newest).Flags.Seen)
	assert.True(t, f.message(t, reply).Flags.Seen)

	changes := f.pending(t)
	require.Len(t, changes, 3, "one change per message and kind")
	assert.Equal(t, domain.PendingChange{
		ID:        changes[1].ID,
		AccountID: f.account.ID,
		MessageID: newest,
		Kind:      domain.ChangeKindSeen,
		Value:     false,
		Version:   2,
	}, changes[1])

	// A sync does not undo a change the server has not taken.
	_, err = f.messages.UpdateMessageStates(t.Context(), f.boxes[domain.MailboxRoleInbox].ID, []domain.MessageState{
		{UID: 2, Flags: domain.MessageFlags{Seen: true, Flagged: true}},
	})
	require.NoError(t, err)
	assert.False(t, f.message(t, newest).Flags.Seen)
	assert.True(t, f.message(t, newest).Flags.Flagged, "a flag with no pending change follows the server")

	_, err = f.messages.SetThreadsFlagged(t.Context(), []domain.ThreadID{f.thread.ID}, false)
	require.NoError(t, err)
	assert.False(t, f.message(t, newest).Flags.Flagged)

	_, err = f.messages.SetThreadsFlagged(t.Context(), []domain.ThreadID{f.thread.ID}, true)
	require.NoError(t, err)
	assert.True(t, f.message(t, newest).Flags.Flagged)
	assert.False(t, f.message(t, reply).Flags.Flagged)

	_, err = f.messages.SetThreadsSeen(t.Context(), []domain.ThreadID{f.thread.ID, 999}, true)
	require.ErrorIs(t, err, domain.ErrThreadNotFound)
	assert.False(t, f.message(t, newest).Flags.Seen, "nothing changes when a thread is missing")
}

func TestArchiveCreatesArchiveFolder(t *testing.T) {
	f := newChangeFixture(t, domain.MailboxRoleInbox, domain.MailboxRoleTrash)
	inbox := f.boxes[domain.MailboxRoleInbox]
	id := f.add(t, domain.MailboxRoleInbox, 5)

	change, err := f.messages.ArchiveThreads(t.Context(), []domain.ThreadID{f.thread.ID})
	require.NoError(t, err)
	assert.Equal(t, domain.Move{{MessageID: id, Role: new(domain.MailboxRoleInbox), MailboxID: &inbox.ID}}, change.Move)

	stored, err := f.mailboxes.ListMailboxesByAccount(t.Context(), f.account.ID)
	require.NoError(t, err)
	require.Len(t, stored, 3)
	archive := stored[0]
	assert.Equal(t, "Archive", archive.Path)
	assert.Equal(t, new(domain.MailboxRoleArchive), archive.Role)
	assert.Zero(t, archive.UIDValidity, "the server has no such folder yet")

	changes := f.pending(t)
	require.Len(t, changes, 1)
	move := changes[0]
	assert.Equal(t, domain.ChangeKindMove, move.Kind)
	assert.Equal(t, domain.Location{MailboxID: inbox.ID, UID: 5, MessageID: id}, move.From)
	assert.Equal(t, archive.ID, move.To)
	assert.Equal(t, []domain.Location{{MailboxID: archive.ID, UID: move.PlaceholderUID(), MessageID: id}}, f.locations(t, id))

	uids, err := f.messages.ListLocationUIDs(t.Context(), archive.ID)
	require.NoError(t, err)
	assert.Empty(t, uids, "a placeholder is not a server UID")

	moving, err := f.messages.ListPendingMoveUIDs(t.Context(), inbox.ID)
	require.NoError(t, err)
	assert.Equal(t, []int64{5}, moving)

	matches, err := f.search.SearchMessages(t.Context(), domain.SearchFilter{Role: new(domain.MailboxRoleInbox), Limit: 10})
	require.NoError(t, err)
	assert.Empty(t, matches, "archived mail leaves the inbox at once")

	// Undo before the server ran the move: the change points back where it started.
	_, err = f.messages.UndoMove(t.Context(), change.Move)
	require.NoError(t, err)
	changes = f.pending(t)
	require.Len(t, changes, 1)
	assert.Equal(t, inbox.ID, changes[0].To)
	assert.Equal(t, int64(2), changes[0].Version)

	completed, err := f.messages.CompletePendingChange(t.Context(), changes[0], domain.ChangeResult{})
	require.NoError(t, err)
	assert.Equal(t, []domain.ThreadID{f.thread.ID}, completed.Threads)
	assert.Equal(t, []domain.Location{{MailboxID: inbox.ID, UID: 5, MessageID: id}}, f.locations(t, id))
	assert.Empty(t, f.pending(t))
}

func TestDeleteAndUndo(t *testing.T) {
	f := newChangeFixture(t, domain.MailboxRoleInbox, domain.MailboxRoleTrash)
	inbox, trash := f.boxes[domain.MailboxRoleInbox], f.boxes[domain.MailboxRoleTrash]
	id := f.add(t, domain.MailboxRoleInbox, 5)

	change, err := f.messages.DeleteThreads(t.Context(), []domain.ThreadID{f.thread.ID})
	require.NoError(t, err)
	assert.Equal(t, domain.Move{{MessageID: id, Role: new(domain.MailboxRoleInbox), MailboxID: &inbox.ID}}, change.Move)

	// The server took the move and named the new UID.
	move := f.pending(t)[0]
	_, err = f.messages.CompletePendingChange(t.Context(), move, domain.ChangeResult{
		MovedTo: &domain.Location{MailboxID: trash.ID, UID: 42, MessageID: id},
	})
	require.NoError(t, err)
	assert.Equal(t, []domain.Location{{MailboxID: trash.ID, UID: 42, MessageID: id}}, f.locations(t, id))
	assert.Empty(t, f.pending(t))

	_, err = f.messages.UndoMove(t.Context(), change.Move)
	require.NoError(t, err)
	back := f.pending(t)[0]
	assert.Equal(t, domain.Location{MailboxID: trash.ID, UID: 42, MessageID: id}, back.From)

	// A delete and another undo come while the server runs the first undo: the change
	// stays, and starts from where the server put the message.
	_, err = f.messages.DeleteThreads(t.Context(), []domain.ThreadID{f.thread.ID})
	require.NoError(t, err)
	_, err = f.messages.UndoMove(t.Context(), change.Move)
	require.NoError(t, err)

	_, err = f.messages.CompletePendingChange(t.Context(), back, domain.ChangeResult{
		MovedTo: &domain.Location{MailboxID: inbox.ID, UID: 6, MessageID: id},
	})
	require.NoError(t, err)
	changes := f.pending(t)
	require.Len(t, changes, 1)
	assert.Equal(t, domain.Location{MailboxID: inbox.ID, UID: 6, MessageID: id}, changes[0].From)
	assert.Equal(t, inbox.ID, changes[0].To)

	_, err = f.messages.CompletePendingChange(t.Context(), changes[0], domain.ChangeResult{})
	require.NoError(t, err)
	assert.Equal(t, []domain.Location{{MailboxID: inbox.ID, UID: 6, MessageID: id}}, f.locations(t, id))

	// A refused move puts the message back.
	_, err = f.messages.DeleteThreads(t.Context(), []domain.ThreadID{f.thread.ID})
	require.NoError(t, err)
	threads, err := f.messages.RevertPendingChange(t.Context(), f.pending(t)[0])
	require.NoError(t, err)
	assert.Equal(t, []domain.ThreadID{f.thread.ID}, threads)
	assert.Equal(t, []domain.Location{{MailboxID: inbox.ID, UID: 6, MessageID: id}}, f.locations(t, id))
	assert.Empty(t, f.pending(t))

	// A move the server took without naming the new UID drops the placeholder; the
	// next sync finds the message there.
	_, err = f.messages.DeleteThreads(t.Context(), []domain.ThreadID{f.thread.ID})
	require.NoError(t, err)
	completed, err := f.messages.CompletePendingChange(t.Context(), f.pending(t)[0], domain.ChangeResult{})
	require.NoError(t, err)
	assert.True(t, completed.Orphans)
	assert.Empty(t, f.locations(t, id))
}

func TestGmailArchiveAndDelete(t *testing.T) {
	f := newChangeFixture(t, domain.MailboxRoleAll, domain.MailboxRoleTrash)
	all, trash := f.boxes[domain.MailboxRoleAll], f.boxes[domain.MailboxRoleTrash]
	id := f.add(t, domain.MailboxRoleAll, 10, domain.MailboxRoleInbox)

	change, err := f.messages.ArchiveThreads(t.Context(), []domain.ThreadID{f.thread.ID})
	require.NoError(t, err)
	assert.Equal(t, domain.Move{{MessageID: id, Role: new(domain.MailboxRoleInbox)}}, change.Move)
	assert.Empty(t, f.message(t, id).LabelRoles)

	changes := f.pending(t)
	require.Len(t, changes, 1)
	assert.Equal(t, domain.ChangeKindInbox, changes[0].Kind)
	assert.False(t, changes[0].Value)

	// The server still has the label until the change runs.
	_, err = f.messages.UpdateMessageStates(t.Context(), all.ID, []domain.MessageState{
		{UID: 10, LabelRoles: []domain.MailboxRole{domain.MailboxRoleInbox}},
	})
	require.NoError(t, err)
	assert.Empty(t, f.message(t, id).LabelRoles)

	_, err = f.messages.UndoMove(t.Context(), change.Move)
	require.NoError(t, err)
	assert.Equal(t, []domain.MailboxRole{domain.MailboxRoleInbox}, f.message(t, id).LabelRoles)
	assert.True(t, f.pending(t)[0].Value)

	deleted, err := f.messages.DeleteThreads(t.Context(), []domain.ThreadID{f.thread.ID})
	require.NoError(t, err)
	assert.Equal(t, domain.Move{{MessageID: id, Role: new(domain.MailboxRoleInbox), MailboxID: &all.ID}}, deleted.Move)

	matches, err := f.search.SearchMessages(t.Context(), domain.SearchFilter{Role: new(domain.MailboxRoleTrash), Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, []domain.MessageMatch{{ID: id, ThreadID: f.thread.ID}}, matches)

	move := f.pending(t)[1]
	assert.Equal(t, trash.ID, move.To)

	_, err = f.messages.UndoMove(t.Context(), deleted.Move)
	require.NoError(t, err)
	changes = f.pending(t)
	require.Len(t, changes, 2)
	assert.Equal(t, all.ID, changes[1].To, "the move goes back to All Mail")
	assert.True(t, changes[0].Value, "and the inbox label is added again")
}

func TestCountUnreadThreads(t *testing.T) {
	f := newChangeFixture(t, domain.MailboxRoleInbox, domain.MailboxRoleTrash)
	f.add(t, domain.MailboxRoleInbox, 1)
	f.add(t, domain.MailboxRoleTrash, 2)

	count := func(filter domain.SearchFilter) int {
		n, err := f.search.CountUnreadThreads(t.Context(), filter)
		require.NoError(t, err)

		return n
	}

	assert.Equal(t, 1, count(domain.SearchFilter{Role: new(domain.MailboxRoleInbox)}))
	assert.Equal(t, 1, count(domain.SearchFilter{Role: new(domain.MailboxRoleTrash)}))
	assert.Equal(t, 0, count(domain.SearchFilter{Flagged: true}))

	_, err := f.messages.SetThreadsSeen(t.Context(), []domain.ThreadID{f.thread.ID}, true)
	require.NoError(t, err)
	assert.Equal(t, 0, count(domain.SearchFilter{Role: new(domain.MailboxRoleInbox)}))
}
