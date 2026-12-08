package mail_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/config"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/service/mail"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
)

var spacesConfig = config.Config{Spaces: map[string]config.Space{
	"work":     {ID: "work", Color: "blue", Aliases: []string{"hello@app1.com", "*@app2.com"}},
	"personal": {ID: "personal", Color: "green", Aliases: []string{"me@app2.com"}},
}}

func newSpaceService(search *fakeSearchStore, messages mail.MessageStore) *mail.Service {
	return mail.New(slog.New(slog.NewTextHandler(io.Discard, nil)), search, messages, &fakeMailboxStore{}, nil, nil, nil, &fakeConfig{cfg: spacesConfig}, &fakeSyncService{})
}

func TestListThreadsInASpace(t *testing.T) {
	work := domain.DeliveredToFilter{Addresses: []string{"hello@app1.com"}, Domains: []string{"app2.com"}, Except: []string{"me@app2.com"}}

	tests := []struct {
		name  string
		query string
		want  domain.SearchFilter
		scope domain.TrashScope
	}{
		{name: "the Space's inbox", want: domain.SearchFilter{Role: role(domain.MailboxRoleInbox), DeliveredTo: &work}},
		{name: "in: widens the role", query: "in:archive", want: domain.SearchFilter{Role: role(domain.MailboxRoleArchive), DeliveredTo: &work}},
		{name: "in:anywhere drops the role", query: "in:anywhere", want: domain.SearchFilter{Anywhere: true, DeliveredTo: &work}, scope: domain.TrashScopeAll},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			search := &fakeSearchStore{}
			_, err := newSpaceService(search, &fakeMessageStore{}).ListThreads(t.Context(), mail.ListThreadsParams{View: mail.View{SpaceID: "work"}, Query: tt.query})
			require.NoError(t, err)

			require.Len(t, search.filters, 1)
			want := tt.want
			want.Limit = 100
			assert.Equal(t, want, search.filters[0])
		})
	}
}

func TestListThreadsInAMissingSpace(t *testing.T) {
	search := &fakeSearchStore{}

	_, err := newSpaceService(search, &fakeMessageStore{}).ListThreads(t.Context(), mail.ListThreadsParams{View: mail.View{SpaceID: "gone"}})
	require.ErrorIs(t, err, mail.ErrSpaceNotFound)
	assert.Empty(t, search.filters)
}

type receivedMessages struct {
	mail.MessageStore

	addresses []domain.ReceivedAddress
	limits    []int
	err       error
}

func (f *receivedMessages) ListReceivedAddresses(_ context.Context, limit int) ([]domain.ReceivedAddress, error) {
	f.limits = append(f.limits, limit)

	return f.addresses, f.err
}

func TestListReceivedAddresses(t *testing.T) {
	at := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	messages := &receivedMessages{addresses: []domain.ReceivedAddress{
		{Email: "me@app2.com", MessageCount: 9, LastReceivedAt: at},
		{Email: "x@app2.com", MessageCount: 4, LastReceivedAt: at},
		{Email: "hello@app1.com", MessageCount: 2, LastReceivedAt: at},
		{Email: "ana@stint.dev", MessageCount: 1, LastReceivedAt: at},
	}}
	service := newSpaceService(&fakeSearchStore{}, messages)

	got, err := service.ListReceivedAddresses(t.Context(), 0)
	require.NoError(t, err)
	assert.Equal(t, []mail.ReceivedAddress{
		{ReceivedAddress: messages.addresses[0], SpaceID: "personal"},
		{ReceivedAddress: messages.addresses[1], SpaceID: "work"},
		{ReceivedAddress: messages.addresses[2], SpaceID: "work"},
		{ReceivedAddress: messages.addresses[3]},
	}, got)

	_, err = service.ListReceivedAddresses(t.Context(), 1000)
	require.NoError(t, err)
	_, err = service.ListReceivedAddresses(t.Context(), 3)
	require.NoError(t, err)
	assert.Equal(t, []int{50, 200, 3}, messages.limits)

	_, err = service.ListReceivedAddresses(t.Context(), -1)
	require.ErrorIs(t, err, mail.ErrInvalidLimit)

	messages.err = errors.New("boom")
	_, err = service.ListReceivedAddresses(t.Context(), 0)
	require.ErrorContains(t, err, "boom")
}

// TestSpacesOnTheStore checks the routing end to end: mail to an exact address of one
// Space stays out of another Space whose domain covers it, and every Space's mail shows
// in All Inboxes.
func TestSpacesOnTheStore(t *testing.T) {
	ctx := t.Context()
	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "inbie.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.NoError(t, sqlite.Migrate(ctx, db))

	accounts := sqlite.NewAccountStore(db, gen.Queries{})
	messages := sqlite.NewMessageStore(db, gen.Queries{})
	accountID, err := accounts.CreateAccount(ctx, domain.Account{Email: "ana@stint.dev", IMAPHost: "imap.stint.dev", IMAPPort: 993, IMAPSecurity: domain.IMAPSecurityTLS, Username: "ana", CreatedAt: time.Now()})
	require.NoError(t, err)

	base := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	create := func(minutes int, deliveredTo string, seen bool) domain.MessageID {
		thread, err := messages.CreateThread(ctx, domain.Thread{AccountID: accountID})
		require.NoError(t, err)

		id, err := messages.CreateMessage(ctx, domain.Message{
			AccountID: accountID,
			ThreadID:  thread,
			Subject:   "hello",
			Addresses: []domain.Address{
				{Kind: domain.AddressKindFrom, Email: "bo@nordicstudio.co"},
				{Kind: domain.AddressKindDeliveredTo, Email: deliveredTo},
			},
			LabelRoles: []domain.MailboxRole{domain.MailboxRoleInbox},
			ReceivedAt: base.Add(time.Duration(minutes) * time.Minute),
			Flags:      domain.MessageFlags{Seen: seen},
		})
		require.NoError(t, err)

		return id
	}
	hello := create(0, "hello@app1.com", false)
	x := create(1, "x@app2.com", false)
	me := create(2, "me@app2.com", false)
	readMe := create(3, "me@app2.com", true)
	other := create(4, "ana@stint.dev", false)

	service := mail.New(slog.New(slog.NewTextHandler(io.Discard, nil)), sqlite.NewSearchStore(db), messages, sqlite.NewMailboxStore(db, gen.Queries{}), nil, nil, nil, &fakeConfig{cfg: spacesConfig}, &fakeSyncService{})
	list := func(view mail.View) []domain.MessageID {
		res, err := service.ListThreads(ctx, mail.ListThreadsParams{View: view})
		require.NoError(t, err)

		ids := make([]domain.MessageID, len(res.Threads))
		for i, thread := range res.Threads {
			ids[i] = thread.MessageID
		}

		return ids
	}

	assert.Equal(t, []domain.MessageID{x, hello}, list(mail.View{SpaceID: "work"}))
	assert.Equal(t, []domain.MessageID{readMe, me}, list(mail.View{SpaceID: "personal"}))
	assert.Equal(t, []domain.MessageID{other, readMe, me, x, hello}, list(mail.View{Role: role(domain.MailboxRoleInbox)}))

	counts, err := service.GetUnreadCounts(ctx)
	require.NoError(t, err)
	assert.Equal(t, 4, counts.AllInboxes)
	assert.Equal(t, map[string]int{"work": 2, "personal": 1}, counts.Spaces)
}
