package sync_test

import (
	"slices"
	"testing"
	"time"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/sync"
)

func (h *harness) pendingChanges(t *testing.T) int {
	t.Helper()

	return h.count(t, `SELECT count(*) FROM pending_changes`)
}

func TestGmailChanges(t *testing.T) {
	h := newHarness(t, nil)
	g := newFakeGmail()
	h.dialer = g

	g.add("[Gmail]/All Mail", 1, 10, `\Inbox`)

	service, _ := h.start(t, t.Context(), testConfig(t), h.messages)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)

	m, ok := h.messageAt(t, "[Gmail]/All Mail", 1)
	require.True(t, ok)

	queued := func(change domain.LocalChange, err error) domain.LocalChange {
		t.Helper()
		require.NoError(t, err)
		service.ChangesQueued(change.Accounts)

		return change
	}

	// The loop waits in IDLE for a minute; a queued change wakes it.
	queued(h.messages.SetThreadsSeen(t.Context(), []domain.ThreadID{m.ThreadID}, true))
	require.Eventually(t, func() bool {
		msg := g.find("[Gmail]/All Mail", 1)
		return msg.flags.Seen && h.pendingChanges(t) == 0
	}, waitFor, 10*time.Millisecond)

	archived := queued(h.messages.ArchiveThreads(t.Context(), []domain.ThreadID{m.ThreadID}))
	require.Eventually(t, func() bool {
		return !slices.Contains(g.find("[Gmail]/All Mail", 1).labels, `\Inbox`) && h.pendingChanges(t) == 0
	}, waitFor, 10*time.Millisecond)

	queued(h.messages.UndoMove(t.Context(), archived.Move))
	require.Eventually(t, func() bool {
		return slices.Contains(g.find("[Gmail]/All Mail", 1).labels, `\Inbox`) && h.pendingChanges(t) == 0
	}, waitFor, 10*time.Millisecond)

	deleted := queued(h.messages.DeleteThreads(t.Context(), []domain.ThreadID{m.ThreadID}))
	require.Eventually(t, func() bool {
		return g.find("[Gmail]/Trash", 1) != nil && h.pendingChanges(t) == 0
	}, waitFor, 10*time.Millisecond)

	trashUID := int64(g.find("[Gmail]/Trash", 1).uid)
	inTrash, ok := h.messageAt(t, "[Gmail]/Trash", trashUID)
	require.True(t, ok, "the placeholder became the server's UID")
	assert.Equal(t, m.ID, inTrash.ID)
	assert.Equal(t, 1, h.count(t, `SELECT count(*) FROM messages`))

	queued(h.messages.UndoMove(t.Context(), deleted.Move))
	require.Eventually(t, func() bool {
		back := g.find("[Gmail]/All Mail", 1)
		return back != nil && slices.Contains(back.labels, `\Inbox`) && g.find("[Gmail]/Trash", 1) == nil && h.pendingChanges(t) == 0
	}, waitFor, 10*time.Millisecond)

	matches, err := h.search.SearchMessages(t.Context(), domain.SearchFilter{Role: new(domain.MailboxRoleInbox), Limit: 10})
	require.NoError(t, err)
	assert.Equal(t, []domain.MessageMatch{{ID: m.ID, ThreadID: m.ThreadID}}, matches)

	writes := g.changes()
	assert.Equal(t, []string{
		`[Gmail]/All Mail [1] \Seen=true`,
		`[Gmail]/All Mail [1] \Inbox=false`,
		`[Gmail]/All Mail [1] \Inbox=true`,
		`[Gmail]/All Mail [1] -> [Gmail]/Trash`,
		`[Gmail]/Trash [1] -> [Gmail]/All Mail`,
		`[Gmail]/All Mail [2] \Inbox=true`,
	}, writes)
}

func TestIMAPArchiveCreatesFolder(t *testing.T) {
	mailboxes := []goimap.ListData{
		{Mailbox: "INBOX", Delim: '/'},
		{Mailbox: "Trash", Delim: '/', Attrs: []goimap.MailboxAttr{goimap.MailboxAttrTrash}},
	}
	h := newHarness(t, mailboxes)
	appendMessages(t, h.server, "INBOX", 0, 2)

	service, _ := h.start(t, t.Context(), testConfig(t), h.messages)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)

	m, ok := h.messageAt(t, "INBOX", 1)
	require.True(t, ok)

	change, err := h.messages.ArchiveThreads(t.Context(), []domain.ThreadID{m.ThreadID})
	require.NoError(t, err)
	service.ChangesQueued(change.Accounts)

	require.Eventually(t, func() bool {
		status, err := h.server.User.Status("Archive", &goimap.StatusOptions{NumMessages: true})
		return err == nil && *status.NumMessages == 2 && h.pendingChanges(t) == 0
	}, waitFor, 10*time.Millisecond)

	archive := h.mailbox(t, "Archive")
	assert.Equal(t, new(domain.MailboxRoleArchive), archive.Role)
	assert.Equal(t, 0, h.count(t, `SELECT count(*) FROM locations WHERE uid < 0`))
	assert.Equal(t, 2, h.count(t, `SELECT count(*) FROM locations WHERE mailbox_id = ?`, archive.ID))

	// Once the server lists the folder, the sync keeps it as the archive.
	h.server.SetMailboxes(append(mailboxes, goimap.ListData{Mailbox: "Archive", Delim: '/'}))
	undo, err := h.messages.UndoMove(t.Context(), change.Move)
	require.NoError(t, err)
	service.ChangesQueued(undo.Accounts)

	require.Eventually(t, func() bool {
		status, err := h.server.User.Status("INBOX", &goimap.StatusOptions{NumMessages: true})
		return err == nil && *status.NumMessages == 2 && h.pendingChanges(t) == 0
	}, waitFor, 10*time.Millisecond)

	assert.Equal(t, new(domain.MailboxRoleArchive), h.mailbox(t, "Archive").Role)
	assert.Equal(t, 2, h.count(t, `SELECT count(*) FROM messages`))
	assert.Equal(t, 2, h.count(t, `SELECT count(*) FROM locations WHERE mailbox_id = ?`, h.mailbox(t, "INBOX").ID))
}

func TestGmailLabelsMoveAndJunk(t *testing.T) {
	h := newHarness(t, nil)
	g := newFakeGmail()
	g.mailboxes = append(g.mailboxes,
		&fakeMailbox{path: "[Gmail]/Spam", role: role(domain.MailboxRoleJunk), uidValidity: 1, uidNext: 1},
		&fakeMailbox{path: "Café", uidValidity: 1, uidNext: 1},
		&fakeMailbox{path: "Work", uidValidity: 1, uidNext: 1},
	)
	h.dialer = g

	g.add("[Gmail]/All Mail", 1, 10, `\Inbox`, "Work")
	g.add("[Gmail]/Spam", 2, 20)

	service, _ := h.start(t, t.Context(), testConfig(t), h.messages)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)

	summaries, err := h.mailboxes.ListMailboxSummaries(t.Context())
	require.NoError(t, err)

	var paths []string
	for _, s := range summaries {
		paths = append(paths, s.Mailbox.Path)
	}

	assert.Equal(t, []string{"[Gmail]/All Mail", "[Gmail]/Spam", "[Gmail]/Trash", "Café", "Work"}, paths, "labels that repeat a role are left out")

	work, cafe := h.mailbox(t, "Work"), h.mailbox(t, "Café")
	inLabel := func(id domain.MailboxID) []domain.MessageMatch {
		t.Helper()

		matches, err := h.search.SearchMessages(t.Context(), domain.SearchFilter{MailboxID: &id, Limit: 10})
		require.NoError(t, err)

		return matches
	}

	m, ok := h.messageAt(t, "[Gmail]/All Mail", 1)
	require.True(t, ok)
	assert.Equal(t, []domain.MessageMatch{{ID: m.ID, ThreadID: m.ThreadID}}, inLabel(work.ID))
	assert.Empty(t, inLabel(cafe.ID))

	junk, err := h.search.SearchMessages(t.Context(), domain.SearchFilter{Role: new(domain.MailboxRoleJunk), Limit: 10})
	require.NoError(t, err)
	assert.Len(t, junk, 1, "spam is synced")

	queued := func(change domain.LocalChange, err error) domain.LocalChange {
		t.Helper()
		require.NoError(t, err)
		service.ChangesQueued(change.Accounts)

		return change
	}

	moved := queued(h.messages.MoveThreads(t.Context(), []domain.ThreadID{m.ThreadID}, cafe.ID))
	assert.Len(t, inLabel(cafe.ID), 1, "the label shows at once")
	require.Eventually(t, func() bool {
		labels := g.find("[Gmail]/All Mail", 1).labels
		return slices.Contains(labels, "Café") && !slices.Contains(labels, `\Inbox`) && h.pendingChanges(t) == 0
	}, waitFor, 10*time.Millisecond)

	queued(h.messages.UndoMove(t.Context(), moved.Move))
	require.Eventually(t, func() bool {
		labels := g.find("[Gmail]/All Mail", 1).labels
		return !slices.Contains(labels, "Café") && slices.Contains(labels, `\Inbox`) && h.pendingChanges(t) == 0
	}, waitFor, 10*time.Millisecond)
	assert.Empty(t, inLabel(cafe.ID))

	queued(h.messages.SetThreadsJunk(t.Context(), []domain.ThreadID{m.ThreadID}, true))
	require.Eventually(t, func() bool {
		return g.find("[Gmail]/Spam", 1) != nil && h.pendingChanges(t) == 0
	}, waitFor, 10*time.Millisecond)

	queued(h.messages.SetThreadsJunk(t.Context(), []domain.ThreadID{m.ThreadID}, false))
	require.Eventually(t, func() bool {
		back := g.find("[Gmail]/All Mail", 1)
		return back != nil && slices.Contains(back.labels, `\Inbox`) && g.find("[Gmail]/Spam", 1) == nil && h.pendingChanges(t) == 0
	}, waitFor, 10*time.Millisecond)

	assert.Equal(t, []string{
		`[Gmail]/All Mail [1] Café=true`,
		`[Gmail]/All Mail [1] \Inbox=false`,
		`[Gmail]/All Mail [1] Café=false`,
		`[Gmail]/All Mail [1] \Inbox=true`,
		`[Gmail]/All Mail [1] -> [Gmail]/Spam`,
		`[Gmail]/Spam [2] -> [Gmail]/All Mail`,
		`[Gmail]/All Mail [2] \Inbox=true`,
	}, g.changes())
}
