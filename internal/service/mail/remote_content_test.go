package mail_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/service/mail"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
)

type remoteContentFixture struct {
	service  *mail.Service
	messages *sqlite.MessageStore
	account  domain.Account
	thread   domain.ThreadID
}

func newRemoteContentFixture(t *testing.T) remoteContentFixture {
	t.Helper()

	ctx := t.Context()
	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "inbie.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.NoError(t, sqlite.Migrate(ctx, db))

	f := remoteContentFixture{messages: sqlite.NewMessageStore(db, gen.Queries{})}
	f.account = domain.Account{
		Email: "Me@Stint.dev", IMAPHost: "imap.stint.dev", IMAPPort: 993, IMAPSecurity: domain.IMAPSecurityTLS, Username: "me",
		CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
	}
	f.account.ID, err = sqlite.NewAccountStore(db, gen.Queries{}).CreateAccount(ctx, f.account)
	require.NoError(t, err)

	f.thread, err = f.messages.CreateThread(ctx, domain.Thread{AccountID: f.account.ID})
	require.NoError(t, err)

	f.service = mail.New(
		discardLogger(),
		nil,
		f.messages,
		nil,
		nil,
		nil,
		sqlite.NewRemoteContentStore(db, gen.Queries{}),
		nil,
		&fakeSyncService{},
	)

	return f
}

func (f remoteContentFixture) receive(t *testing.T, from string, minutes int) domain.MessageID {
	t.Helper()

	id, err := f.messages.CreateMessage(t.Context(), domain.Message{
		AccountID: f.account.ID,
		ThreadID:  f.thread,
		Subject:   "News",
		Addresses: []domain.Address{
			{Kind: domain.AddressKindFrom, Email: from},
			{Kind: domain.AddressKindTo, Email: "me@stint.dev"},
		},
		LabelRoles: []domain.MailboxRole{domain.MailboxRoleInbox},
		ReceivedAt: time.Date(2026, 12, 8, 9, minutes, 0, 0, time.UTC),
		Size:       100,
	})
	require.NoError(t, err)

	return id
}

// remoteContent returns, by message, whether the message was allowed and its sender
// trusted.
func (f remoteContentFixture) remoteContent(t *testing.T) map[domain.MessageID][2]bool {
	t.Helper()

	messages, err := f.service.GetThread(t.Context(), f.thread)
	require.NoError(t, err)

	got := map[domain.MessageID][2]bool{}
	for _, m := range messages {
		got[m.Message.ID] = [2]bool{m.RemoteContentAllowed, m.SenderTrusted}
	}

	return got
}

func TestTrustSender(t *testing.T) {
	f := newRemoteContentFixture(t)
	ctx := t.Context()

	news := f.receive(t, "news@mail.shop.example", 0)
	lena := f.receive(t, "lena@nordicstudio.co", 1)
	// Mail to the account "from" its own address, which it did not send, is how the
	// address is forged, so it is not trusted.
	forged := f.receive(t, "me@stint.dev", 2)
	assert.Equal(t, map[domain.MessageID][2]bool{news: {}, lena: {}, forged: {}}, f.remoteContent(t),
		"no sender is trusted at first")

	sender, err := f.service.TrustSender(ctx, " @Mail.Shop.Example ")
	require.NoError(t, err)
	assert.Equal(t, "shop.example", sender.Sender)

	_, err = f.service.TrustSender(ctx, "Lena@NordicStudio.co")
	require.NoError(t, err)

	assert.Equal(t, map[domain.MessageID][2]bool{news: {false, true}, lena: {false, true}, forged: {}}, f.remoteContent(t))

	senders, err := f.service.ListTrustedSenders(ctx)
	require.NoError(t, err)
	require.Len(t, senders, 2)
	assert.Equal(t, "lena@nordicstudio.co", senders[0].Sender)
	assert.Equal(t, "shop.example", senders[1].Sender)

	require.NoError(t, f.service.RemoveTrustedSender(ctx, "SHOP.example"))
	require.ErrorIs(t, f.service.RemoveTrustedSender(ctx, "shop.example"), mail.ErrTrustedSenderNotFound)
	assert.Equal(t, [2]bool{}, f.remoteContent(t)[news])

	_, err = f.service.TrustSender(ctx, "not a sender")
	require.ErrorIs(t, err, mail.ErrInvalidTrustedSender)
	require.ErrorIs(t, f.service.RemoveTrustedSender(ctx, "localhost"), mail.ErrInvalidTrustedSender)
}

func TestAllowRemoteContent(t *testing.T) {
	f := newRemoteContentFixture(t)
	ctx := t.Context()

	first := f.receive(t, "promo@shop.example", 0)
	second := f.receive(t, "promo@shop.example", 1)

	require.NoError(t, f.service.AllowRemoteContent(ctx, first))
	assert.Equal(t, map[domain.MessageID][2]bool{first: {true, false}, second: {}}, f.remoteContent(t),
		"the choice covers that message only, and does not trust its sender")

	require.ErrorIs(t, f.service.AllowRemoteContent(ctx, second+100), mail.ErrMessageNotFound)
}

var _ mail.RemoteContentStore = (*sqlite.RemoteContentStore)(nil)
