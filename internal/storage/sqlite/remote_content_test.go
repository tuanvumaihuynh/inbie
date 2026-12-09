package sqlite_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
)

func TestTrustedSenders(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	store := sqlite.NewRemoteContentStore(f.db, gen.Queries{})

	require.NoError(t, store.TrustSender(ctx, domain.TrustedSender{Sender: "news.example.com", TrustedAt: testTime(0)}))
	require.NoError(t, store.TrustSender(ctx, domain.TrustedSender{Sender: "lena@nordicstudio.co", TrustedAt: testTime(1)}))
	require.NoError(t, store.TrustSender(ctx, domain.TrustedSender{Sender: "lena@nordicstudio.co", TrustedAt: testTime(2)}))

	senders, err := store.ListTrustedSenders(ctx)
	require.NoError(t, err)
	assert.Equal(t, []domain.TrustedSender{
		{Sender: "lena@nordicstudio.co", TrustedAt: testTime(1)},
		{Sender: "news.example.com", TrustedAt: testTime(0)},
	}, senders, "sorted, and trusting again keeps the first time")

	require.NoError(t, store.DeleteTrustedSender(ctx, "news.example.com"))
	require.ErrorIs(t, store.DeleteTrustedSender(ctx, "news.example.com"), domain.ErrTrustedSenderNotFound)

	senders, err = store.ListTrustedSenders(ctx)
	require.NoError(t, err)
	assert.Equal(t, []domain.TrustedSender{{Sender: "lena@nordicstudio.co", TrustedAt: testTime(1)}}, senders)
}

func TestListThreadMessagesRemoteContent(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	store := sqlite.NewRemoteContentStore(f.db, gen.Queries{})

	from := func(subject, email string, minutes int) domain.MessageID {
		message := f.testMessage(subject, testTime(minutes))
		message.Addresses = []domain.Address{
			{Kind: domain.AddressKindFrom, Email: email},
			{Kind: domain.AddressKindTo, Email: "me@stint.dev"},
		}

		return f.createMessage(t, message)
	}

	stranger := from("stranger", "promo@shop.example", 0)
	allowed := from("allowed", "deals@shop.example", 1)
	address := from("trusted address", "lena@nordicstudio.co", 2)
	subdomain := from("trusted domain", "team@mail.stint.app", 3)
	own := from("own address", "me@stint.dev", 4)
	ownToOther := f.testMessage("own address to someone else", testTime(12))
	ownToOther.Addresses = []domain.Address{
		{Kind: domain.AddressKindFrom, Email: "me@stint.dev"},
		{Kind: domain.AddressKindTo, Email: "list@lists.example"},
	}
	ownElsewhere := f.createMessage(t, ownToOther)
	forgedAlias := f.testMessage("forged alias", testTime(13))
	forgedAlias.Addresses = []domain.Address{
		{Kind: domain.AddressKindFrom, Email: "hi@alias.example"},
		{Kind: domain.AddressKindDeliveredTo, Email: "hi@alias.example"},
	}
	forgedAliasID := f.createMessage(t, forgedAlias)
	gmailSent := from("sent to on gmail", "dee@partner.example", 5)
	folderSent := from("sent to in a folder", "kai@partner.example", 6)
	alias := from("sent from an alias", "hi@alias.example", 7)

	sent := f.testMessage("Hello", testTime(10))
	sent.LabelRoles = []domain.MailboxRole{domain.MailboxRoleSent}
	sent.Addresses = []domain.Address{
		{Kind: domain.AddressKindFrom, Email: "hi@alias.example"},
		{Kind: domain.AddressKindTo, Email: "dee@partner.example"},
		{Kind: domain.AddressKindDeliveredTo, Email: "promo@shop.example"},
	}
	f.createMessage(t, sent)

	sentBox := createMailbox(t, sqlite.NewMailboxStore(f.db, gen.Queries{}), domain.Mailbox{
		AccountID: f.account.ID, Path: "Sent", Role: new(domain.MailboxRoleSent), UIDValidity: 1, UIDNext: 1,
	})
	inFolder := f.testMessage("Hi Kai", testTime(11))
	inFolder.LabelRoles = nil
	inFolder.Addresses = []domain.Address{
		{Kind: domain.AddressKindFrom, Email: "me@stint.dev"},
		{Kind: domain.AddressKindCc, Email: "kai@partner.example"},
	}
	inFolderID := f.createMessage(t, inFolder)
	require.NoError(t, f.messages.AddLocation(ctx, domain.Location{MailboxID: sentBox.ID, UID: 1, MessageID: inFolderID}))

	require.NoError(t, store.TrustSender(ctx, domain.TrustedSender{Sender: "lena@nordicstudio.co", TrustedAt: testTime(0)}))
	require.NoError(t, store.TrustSender(ctx, domain.TrustedSender{Sender: "stint.app", TrustedAt: testTime(0)}))
	require.NoError(t, store.AllowRemoteContent(ctx, allowed, testTime(0)))
	require.NoError(t, store.AllowRemoteContent(ctx, allowed, testTime(1)))
	require.ErrorIs(t, store.AllowRemoteContent(ctx, inFolderID+100, testTime(0)), domain.ErrMessageNotFound)

	messages, err := f.messages.ListThreadMessages(ctx, f.thread.ID)
	require.NoError(t, err)

	byID := map[domain.MessageID]domain.ThreadMessage{}
	for _, m := range messages {
		byID[m.Message.ID] = m
	}

	tests := []struct {
		name    string
		id      domain.MessageID
		allowed bool
		trusted bool
	}{
		{name: "a stranger the person only received at", id: stranger},
		{name: "a message whose content was loaded", id: allowed, allowed: true},
		{name: "a trusted address", id: address, trusted: true},
		{name: "a subdomain of a trusted domain", id: subdomain, trusted: true},
		{name: "the account's own address, sent to itself but not sent by you", id: own},
		{name: "the account's own address to someone else", id: ownElsewhere, trusted: true},
		{name: "an alias you send from, received at itself", id: forgedAliasID},
		{name: "an address Gmail mail was sent to", id: gmailSent, trusted: true},
		{name: "an address mail in the Sent folder was sent to", id: folderSent, trusted: true},
		{name: "an address mail was sent from", id: alias, trusted: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, ok := byID[tt.id]
			require.True(t, ok)
			assert.Equal(t, tt.allowed, m.RemoteContentAllowed, "allowed")
			assert.Equal(t, tt.trusted, m.SenderTrusted, "trusted")
		})
	}

	require.NoError(t, f.messages.DeleteMessage(ctx, allowed))

	var rows int
	require.NoError(t, sqlite.Reader(f.db).QueryRowContext(ctx, "SELECT count(*) FROM remote_content_messages").Scan(&rows))
	assert.Zero(t, rows, "the choice goes with its message")
}
