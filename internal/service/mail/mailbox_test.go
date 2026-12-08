package mail_test

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/service/mail"
)

type fakeMailboxStore struct {
	mailboxes []domain.MailboxSummary
}

func (f *fakeMailboxStore) GetMailboxByID(_ context.Context, id domain.MailboxID) (domain.Mailbox, error) {
	for _, s := range f.mailboxes {
		if s.Mailbox.ID == id {
			return s.Mailbox, nil
		}
	}

	return domain.Mailbox{}, domain.ErrMailboxNotFound
}

func (f *fakeMailboxStore) ListMailboxSummaries(context.Context) ([]domain.MailboxSummary, error) {
	return f.mailboxes, nil
}

func (f *fakeMailboxStore) ListMailboxesByAccount(_ context.Context, accountID domain.AccountID) ([]domain.Mailbox, error) {
	var out []domain.Mailbox
	for _, s := range f.mailboxes {
		if s.Mailbox.AccountID == accountID {
			out = append(out, s.Mailbox)
		}
	}

	return out, nil
}

func newMailboxService(search *fakeSearchStore, messages *fakeMessageStore, mailboxes *fakeMailboxStore) *mail.Service {
	return mail.New(discardLogger(), search, messages, mailboxes, nil, nil, nil, nil, &fakeSyncService{})
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestListMailboxes(t *testing.T) {
	mailboxes := &fakeMailboxStore{mailboxes: []domain.MailboxSummary{
		{Mailbox: domain.Mailbox{ID: 1, Path: "INBOX", Role: role(domain.MailboxRoleInbox)}, Threads: 4, Unread: 2},
		{Mailbox: domain.Mailbox{ID: 2, Path: "Projects", Delimiter: "/"}, Threads: 1},
	}}

	got, err := newMailboxService(&fakeSearchStore{}, &fakeMessageStore{}, mailboxes).ListMailboxes(t.Context())
	require.NoError(t, err)
	assert.Equal(t, mailboxes.mailboxes, got)
}

func TestListThreadsInAMailbox(t *testing.T) {
	mailboxes := &fakeMailboxStore{mailboxes: []domain.MailboxSummary{
		{Mailbox: domain.Mailbox{ID: 2, Path: "Projects"}},
		{Mailbox: domain.Mailbox{ID: 3, Path: "Junk", Role: role(domain.MailboxRoleJunk)}},
	}}

	tests := []struct {
		name  string
		view  mail.View
		query string
		want  domain.SearchFilter
		scope domain.TrashScope
	}{
		{
			name: "a folder",
			view: mail.View{MailboxID: new(domain.MailboxID(2))},
			want: domain.SearchFilter{MailboxID: new(domain.MailboxID(2))},
		},
		{
			name:  "the junk mailbox lists its junk",
			view:  mail.View{MailboxID: new(domain.MailboxID(3))},
			want:  domain.SearchFilter{MailboxID: new(domain.MailboxID(3)), Role: role(domain.MailboxRoleJunk)},
			scope: domain.TrashScopeJunk,
		},
		{
			name:  "in: replaces the mailbox",
			view:  mail.View{MailboxID: new(domain.MailboxID(2))},
			query: "in:inbox",
			want:  domain.SearchFilter{Role: role(domain.MailboxRoleInbox)},
		},
		{
			name:  "in:junk",
			view:  mail.View{Role: role(domain.MailboxRoleInbox)},
			query: "in:junk",
			want:  domain.SearchFilter{Role: role(domain.MailboxRoleJunk)},
			scope: domain.TrashScopeJunk,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			search := &fakeSearchStore{}
			messages := &fakeMessageStore{}
			_, err := newMailboxService(search, messages, mailboxes).ListThreads(t.Context(), mail.ListThreadsParams{View: tt.view, Query: tt.query})
			require.NoError(t, err)

			require.Len(t, search.filters, 1)
			want := tt.want
			want.Limit = 100
			assert.Equal(t, want, search.filters[0])
			assert.Equal(t, []domain.TrashScope{tt.scope}, messages.scopes)
		})
	}

	_, err := newMailboxService(&fakeSearchStore{}, &fakeMessageStore{}, mailboxes).ListThreads(t.Context(), mail.ListThreadsParams{View: mail.View{MailboxID: new(domain.MailboxID(9))}})
	require.ErrorIs(t, err, mail.ErrMailboxNotFound)
}

type moveStore struct {
	fakeMessageStore

	moved  []domain.MailboxID
	junked []bool
	err    error
}

var testMove = domain.Move{{MessageID: 70, Role: role(domain.MailboxRoleInbox), MailboxID: new(domain.MailboxID(1))}}

func (s *moveStore) MoveThreads(_ context.Context, _ []domain.ThreadID, mailboxID domain.MailboxID) (domain.LocalChange, error) {
	s.moved = append(s.moved, mailboxID)

	return domain.LocalChange{Threads: []domain.ThreadID{7}, Accounts: []domain.AccountID{2}, Move: testMove}, s.err
}

func (s *moveStore) SetThreadsJunk(_ context.Context, _ []domain.ThreadID, junk bool) (domain.LocalChange, error) {
	s.junked = append(s.junked, junk)

	return domain.LocalChange{Threads: []domain.ThreadID{7}, Accounts: []domain.AccountID{2}, Move: testMove}, s.err
}

func TestMoveAndSetJunk(t *testing.T) {
	store := &moveStore{}
	syncService := &fakeSyncService{}
	service := mail.New(discardLogger(), nil, store, nil, nil, nil, nil, nil, syncService)

	move, err := service.Move(t.Context(), mail.MoveParams{ThreadIDs: []domain.ThreadID{7}, MailboxID: 4})
	require.NoError(t, err)
	assert.Equal(t, testMove, move)
	assert.Equal(t, []domain.MailboxID{4}, store.moved)

	move, err = service.SetJunk(t.Context(), mail.SetJunkParams{ThreadIDs: []domain.ThreadID{7}, Junk: true})
	require.NoError(t, err)
	assert.Equal(t, testMove, move)
	assert.Equal(t, []bool{true}, store.junked)

	assert.Equal(t, []domain.ThreadID{7, 7}, syncService.published)
	assert.Equal(t, []domain.AccountID{2, 2}, syncService.queued, "the sync sends both to the server")

	for _, tt := range []struct {
		err  error
		want error
	}{
		{err: domain.ErrMailboxNotFound, want: mail.ErrMailboxNotFound},
		{err: domain.ErrMailboxOfOtherAccount, want: mail.ErrOtherAccount},
		{err: domain.ErrNoJunkMailbox, want: mail.ErrNoJunkMailbox},
		{err: domain.ErrNoInboxMailbox, want: mail.ErrNoInboxMailbox},
		{err: domain.ErrThreadNotFound, want: mail.ErrThreadNotFound},
	} {
		store.err = tt.err
		_, err := service.Move(t.Context(), mail.MoveParams{ThreadIDs: []domain.ThreadID{7}, MailboxID: 4})
		require.ErrorIs(t, err, tt.want)

		_, err = service.SetJunk(t.Context(), mail.SetJunkParams{ThreadIDs: []domain.ThreadID{7}})
		require.ErrorIs(t, err, tt.want)
	}
}

func TestGetUnreadCountsCountsJunk(t *testing.T) {
	search := &countingSearchStore{}
	counts, err := newService(&fakeSearchStore{SearchStore: search}, &fakeMessageStore{}, &fakeSyncService{}).GetUnreadCounts(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 3, counts.Mailboxes[domain.MailboxRoleJunk])
	assert.Contains(t, search.roles, domain.MailboxRoleJunk)
}

type countingSearchStore struct {
	mail.SearchStore

	roles []domain.MailboxRole
}

func (s *countingSearchStore) CountUnreadThreads(_ context.Context, filter domain.SearchFilter) (int, error) {
	if filter.Role == nil {
		return 1, nil
	}

	s.roles = append(s.roles, *filter.Role)
	if *filter.Role == domain.MailboxRoleJunk {
		return 3, nil
	}

	return 0, nil
}
