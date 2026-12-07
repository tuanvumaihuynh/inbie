package sqlite_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// folder adds a mailbox with no role at path.
func (f changeFixture) folder(t *testing.T, path string) domain.Mailbox {
	t.Helper()

	return createMailbox(t, f.mailboxes, domain.Mailbox{
		AccountID:   f.account.ID,
		Path:        path,
		Delimiter:   "/",
		UIDValidity: 1,
		UIDNext:     1,
	})
}

func (f changeFixture) matches(t *testing.T, filter domain.SearchFilter) []domain.MessageID {
	t.Helper()

	filter.Limit = 10
	matches, err := f.search.SearchMessages(t.Context(), filter)
	require.NoError(t, err)

	ids := []domain.MessageID{}
	for _, m := range matches {
		ids = append(ids, m.ID)
	}

	return ids
}

func TestMoveThreadsAndUndo(t *testing.T) {
	f := newChangeFixture(t, domain.MailboxRoleInbox, domain.MailboxRoleSent, domain.MailboxRoleJunk)
	inbox := f.boxes[domain.MailboxRoleInbox]
	projects := f.folder(t, "Projects")
	id := f.add(t, domain.MailboxRoleInbox, 5)
	reply := f.add(t, domain.MailboxRoleSent, 6)

	change, err := f.messages.MoveThreads(t.Context(), []domain.ThreadID{f.thread.ID}, projects.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.Move{{MessageID: id, Role: new(domain.MailboxRoleInbox), MailboxID: &inbox.ID}}, change.Move)
	assert.Equal(t, []domain.AccountID{f.account.ID}, change.Accounts)

	changes := f.pending(t)
	require.Len(t, changes, 1, "mail the person sent stays")
	assert.Equal(t, domain.ChangeKindMove, changes[0].Kind)
	assert.Equal(t, projects.ID, changes[0].To)
	assert.Equal(t, []domain.Location{{MailboxID: projects.ID, UID: changes[0].PlaceholderUID(), MessageID: id}}, f.locations(t, id))

	assert.Empty(t, f.matches(t, domain.SearchFilter{Role: new(domain.MailboxRoleInbox)}))
	assert.Equal(t, []domain.MessageID{id}, f.matches(t, domain.SearchFilter{MailboxID: &projects.ID}))

	_, err = f.messages.MoveThreads(t.Context(), []domain.ThreadID{f.thread.ID}, projects.ID)
	require.NoError(t, err)
	assert.Len(t, f.pending(t), 1, "a second move to the same mailbox changes nothing")

	_, err = f.messages.UndoMove(t.Context(), change.Move)
	require.NoError(t, err)
	changes = f.pending(t)
	require.Len(t, changes, 1)
	assert.Equal(t, inbox.ID, changes[0].To)
	assert.Equal(t, []domain.MessageID{id}, f.matches(t, domain.SearchFilter{Role: new(domain.MailboxRoleInbox)}))
	assert.Equal(t, []domain.Location{{MailboxID: f.boxes[domain.MailboxRoleSent].ID, UID: 6, MessageID: reply}}, f.locations(t, reply))

	_, err = f.messages.MoveThreads(t.Context(), []domain.ThreadID{f.thread.ID}, 999)
	require.ErrorIs(t, err, domain.ErrMailboxNotFound)
}

func TestMoveThreadsToAnotherAccount(t *testing.T) {
	f := newChangeFixture(t, domain.MailboxRoleInbox)
	f.add(t, domain.MailboxRoleInbox, 1)

	other, err := f.accounts.CreateAccount(t.Context(), testAccount("other@stint.dev"))
	require.NoError(t, err)
	theirs := createMailbox(t, f.mailboxes, domain.Mailbox{AccountID: other, Path: "Projects", UIDValidity: 1, UIDNext: 1})

	_, err = f.messages.MoveThreads(t.Context(), []domain.ThreadID{f.thread.ID}, theirs.ID)
	require.ErrorIs(t, err, domain.ErrMailboxOfOtherAccount)
}

func TestSetThreadsJunk(t *testing.T) {
	f := newChangeFixture(t, domain.MailboxRoleInbox, domain.MailboxRoleJunk)
	inbox, junk := f.boxes[domain.MailboxRoleInbox], f.boxes[domain.MailboxRoleJunk]
	id := f.add(t, domain.MailboxRoleInbox, 5)
	require.NoError(t, f.messages.PutMessageBody(t.Context(), domain.MessageBody{MessageID: id, Text: "The invoice is attached."}))
	require.Equal(t, []domain.MessageID{id}, f.matches(t, domain.SearchFilter{Words: []string{"invoice"}}))

	change, err := f.messages.SetThreadsJunk(t.Context(), []domain.ThreadID{f.thread.ID}, true)
	require.NoError(t, err)
	assert.Equal(t, domain.Move{{MessageID: id, Role: new(domain.MailboxRoleInbox), MailboxID: &inbox.ID}}, change.Move)

	assert.Empty(t, f.matches(t, domain.SearchFilter{Role: new(domain.MailboxRoleInbox)}))
	assert.Empty(t, f.matches(t, domain.SearchFilter{Words: []string{"invoice"}}), "a plain search leaves junk out")
	assert.Equal(t, []domain.MessageID{id}, f.matches(t, domain.SearchFilter{Role: new(domain.MailboxRoleJunk)}))
	assert.Equal(t, []domain.MessageID{id}, f.matches(t, domain.SearchFilter{MailboxID: &junk.ID, Role: new(domain.MailboxRoleJunk)}))
	assert.Equal(t, []domain.MessageID{id}, f.matches(t, domain.SearchFilter{Words: []string{"invoice"}, Anywhere: true}))

	unread, err := f.search.CountUnreadThreads(t.Context(), domain.SearchFilter{Role: new(domain.MailboxRoleJunk)})
	require.NoError(t, err)
	assert.Equal(t, 1, unread)

	summaries, err := f.messages.ListThreadSummaries(t.Context(), []domain.MessageID{id}, domain.TrashScopeJunk)
	require.NoError(t, err)
	require.Len(t, summaries, 1)
	assert.Equal(t, 1, summaries[0].MessageCount)

	_, err = f.messages.SetThreadsJunk(t.Context(), []domain.ThreadID{f.thread.ID}, false)
	require.NoError(t, err)
	changes := f.pending(t)
	require.Len(t, changes, 1)
	assert.Equal(t, inbox.ID, changes[0].To, "not junk goes back to the inbox")
	assert.Equal(t, []domain.MessageID{id}, f.matches(t, domain.SearchFilter{Role: new(domain.MailboxRoleInbox)}))

	none := newChangeFixture(t, domain.MailboxRoleInbox)
	none.add(t, domain.MailboxRoleInbox, 1)
	_, err = none.messages.SetThreadsJunk(t.Context(), []domain.ThreadID{none.thread.ID}, true)
	require.ErrorIs(t, err, domain.ErrNoJunkMailbox)
}

func TestSaveMailboxMessagesSkipsMailAPendingMoveTakesOut(t *testing.T) {
	f := newChangeFixture(t, domain.MailboxRoleInbox, domain.MailboxRoleJunk)
	inbox := f.boxes[domain.MailboxRoleInbox]
	id := f.add(t, domain.MailboxRoleInbox, 5)

	// A sync listed UID 5 as new mail, then the person marked it junk before the sync
	// stored it.
	_, err := f.messages.SetThreadsJunk(t.Context(), []domain.ThreadID{f.thread.ID}, true)
	require.NoError(t, err)

	inbox.UIDNext = 6
	_, err = f.messages.SaveMailboxMessages(t.Context(), inbox, []domain.LocatedMessage{{UID: 5, Message: f.testMessage("Invoice", testTime(5))}})
	require.NoError(t, err)

	assert.Empty(t, f.matches(t, domain.SearchFilter{Role: new(domain.MailboxRoleInbox)}), "junk stays out of the inbox")
	assert.Equal(t, []domain.MessageID{id}, f.matches(t, domain.SearchFilter{Role: new(domain.MailboxRoleJunk)}))
	assert.Len(t, f.locations(t, id), 1)
}

func TestGmailMoveToLabel(t *testing.T) {
	f := newChangeFixture(t, domain.MailboxRoleAll, domain.MailboxRoleTrash, domain.MailboxRoleJunk)
	all, junk := f.boxes[domain.MailboxRoleAll], f.boxes[domain.MailboxRoleJunk]
	projects := f.folder(t, "Projects")
	id := f.add(t, domain.MailboxRoleAll, 10, domain.MailboxRoleInbox)

	change, err := f.messages.MoveThreads(t.Context(), []domain.ThreadID{f.thread.ID}, projects.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.Move{{MessageID: id, Role: new(domain.MailboxRoleInbox), LabelID: &projects.ID}}, change.Move)
	assert.Empty(t, f.message(t, id).LabelRoles)
	assert.Equal(t, []domain.MessageID{id}, f.matches(t, domain.SearchFilter{MailboxID: &projects.ID}))

	changes := f.pending(t)
	require.Len(t, changes, 2)
	assert.Equal(t, domain.ChangeKindLabel, changes[0].Kind)
	assert.True(t, changes[0].Value)
	assert.Equal(t, projects.ID, changes[0].To)
	assert.Equal(t, domain.ChangeKindInbox, changes[1].Kind)
	assert.False(t, changes[1].Value)

	// The server has neither change yet: the sync keeps the local labels.
	_, err = f.messages.UpdateMessageStates(t.Context(), all.ID, []domain.MessageState{
		{UID: 10, LabelRoles: []domain.MailboxRole{domain.MailboxRoleInbox}, GmailLabels: []string{}},
	})
	require.NoError(t, err)
	assert.Equal(t, []domain.MessageID{id}, f.matches(t, domain.SearchFilter{MailboxID: &projects.ID}))
	assert.Empty(t, f.message(t, id).LabelRoles)

	_, err = f.messages.UndoMove(t.Context(), change.Move)
	require.NoError(t, err)
	assert.Empty(t, f.matches(t, domain.SearchFilter{MailboxID: &projects.ID}))
	assert.Equal(t, []domain.MailboxRole{domain.MailboxRoleInbox}, f.message(t, id).LabelRoles)

	changes = f.pending(t)
	require.Len(t, changes, 2)
	assert.False(t, changes[0].Value, "the label comes off again")
	assert.True(t, changes[1].Value)

	// Junk moves the message to the junk mailbox; not junk brings it to All Mail with
	// the inbox label.
	_, err = f.messages.SetThreadsJunk(t.Context(), []domain.ThreadID{f.thread.ID}, true)
	require.NoError(t, err)
	assert.Equal(t, junk.ID, f.locations(t, id)[0].MailboxID)
	assert.Empty(t, f.matches(t, domain.SearchFilter{Role: new(domain.MailboxRoleInbox)}))

	_, err = f.messages.SetThreadsJunk(t.Context(), []domain.ThreadID{f.thread.ID}, false)
	require.NoError(t, err)
	assert.Equal(t, all.ID, f.locations(t, id)[0].MailboxID)
	assert.Equal(t, []domain.MessageID{id}, f.matches(t, domain.SearchFilter{Role: new(domain.MailboxRoleInbox)}))
}

func TestGmailLabelsFollowTheServer(t *testing.T) {
	f := newChangeFixture(t, domain.MailboxRoleAll)
	all := f.boxes[domain.MailboxRoleAll]
	projects := f.folder(t, "Projects")
	receipts := f.folder(t, "Receipts")

	m := f.testMessage("Invoice", testTime(1))
	m.GmailLabels = []string{"Projects", "Unknown"}
	_, err := f.messages.SaveMailboxMessages(t.Context(), all, []domain.LocatedMessage{{UID: 1, Message: m}})
	require.NoError(t, err)
	id, err := f.messages.GetMessageIDByLocation(t.Context(), all.ID, 1)
	require.NoError(t, err)
	thread := f.message(t, id).ThreadID
	assert.Equal(t, []domain.MessageID{id}, f.matches(t, domain.SearchFilter{MailboxID: &projects.ID}))

	_, err = f.messages.UpdateMessageStates(t.Context(), all.ID, []domain.MessageState{
		{UID: 1, LabelRoles: []domain.MailboxRole{domain.MailboxRoleInbox}, GmailLabels: []string{"Receipts"}},
	})
	require.NoError(t, err)
	assert.Empty(t, f.matches(t, domain.SearchFilter{MailboxID: &projects.ID}))
	assert.Equal(t, []domain.MessageID{id}, f.matches(t, domain.SearchFilter{MailboxID: &receipts.ID}))

	// A refused label change takes the label back off.
	_, err = f.messages.MoveThreads(t.Context(), []domain.ThreadID{thread}, projects.ID)
	require.NoError(t, err)
	label := f.pending(t)[0]
	require.Equal(t, domain.ChangeKindLabel, label.Kind)

	threads, err := f.messages.RevertPendingChange(t.Context(), label)
	require.NoError(t, err)
	assert.Equal(t, []domain.ThreadID{thread}, threads)
	assert.Empty(t, f.matches(t, domain.SearchFilter{MailboxID: &projects.ID}))
}

func TestListMailboxSummaries(t *testing.T) {
	f := newChangeFixture(t, domain.MailboxRoleTrash, domain.MailboxRoleInbox, domain.MailboxRoleJunk)
	parent := f.folder(t, "Parent")
	child := f.folder(t, "Parent/Projects")
	f.add(t, domain.MailboxRoleInbox, 1)
	f.add(t, domain.MailboxRoleJunk, 2)

	plans := f.createMessage(t, f.testMessage("Plans", testTime(3)))
	require.NoError(t, f.messages.AddLocation(t.Context(), domain.Location{MailboxID: child.ID, UID: 3, MessageID: plans}))

	summaries, err := f.mailboxes.ListMailboxSummaries(t.Context())
	require.NoError(t, err)

	var paths []string
	byPath := map[string]domain.MailboxSummary{}
	for _, s := range summaries {
		paths = append(paths, s.Mailbox.Path)
		byPath[s.Mailbox.Path] = s
	}

	assert.Equal(t, []string{"inbox", "junk", "trash", "Parent", "Parent/Projects"}, paths)
	assert.Equal(t, 1, byPath["inbox"].Threads)
	assert.Equal(t, 1, byPath["inbox"].Unread)
	assert.Equal(t, 1, byPath["junk"].Threads)
	assert.Equal(t, 1, byPath["junk"].Unread)
	assert.Equal(t, 1, byPath["Parent/Projects"].Threads)
	assert.Nil(t, byPath["Parent"].ParentID)
	assert.Equal(t, &parent.ID, byPath["Parent/Projects"].ParentID)
	assert.Equal(t, "Projects", byPath["Parent/Projects"].Mailbox.Name())
}
