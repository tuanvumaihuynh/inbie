package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

func TestMessageRoles(t *testing.T) {
	tests := []struct {
		roles   domain.MessageRoles
		shown   *domain.MailboxRole
		trashed bool
		sent    bool
	}{
		{roles: nil},
		{roles: domain.MessageRoles{domain.MailboxRoleAll}, shown: new(domain.MailboxRoleArchive)},
		{roles: domain.MessageRoles{domain.MailboxRoleAll, domain.MailboxRoleSent, domain.MailboxRoleInbox}, shown: new(domain.MailboxRoleInbox), sent: true},
		{roles: domain.MessageRoles{domain.MailboxRoleSent, domain.MailboxRoleTrash}, shown: new(domain.MailboxRoleSent), trashed: true, sent: true},
		{roles: domain.MessageRoles{domain.MailboxRoleTrash}, trashed: true},
		{roles: domain.MessageRoles{domain.MailboxRoleDrafts, domain.MailboxRoleArchive}, shown: new(domain.MailboxRoleDrafts), sent: true},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.shown, tt.roles.Shown(), tt.roles)
		assert.Equal(t, tt.trashed, tt.roles.Trashed(), tt.roles)
		assert.Equal(t, tt.sent, tt.roles.Sent(), tt.roles)
	}
}

func TestNewestReceived(t *testing.T) {
	received, sent := domain.MessageRoles{domain.MailboxRoleInbox}, domain.MessageRoles{domain.MailboxRoleSent}

	assert.Equal(t, -1, domain.NewestReceived(nil))
	assert.Equal(t, 1, domain.NewestReceived([]domain.MessageRoles{received, received, sent}))
	assert.Equal(t, 1, domain.NewestReceived([]domain.MessageRoles{sent, sent}), "all sent: the newest")
}

func TestMailboxNameAndTree(t *testing.T) {
	parent := domain.Mailbox{AccountID: 1, Path: "Clients", Delimiter: "/"}
	child := domain.Mailbox{AccountID: 1, Path: "Clients/Nordic", Delimiter: "/"}
	sibling := domain.Mailbox{AccountID: 1, Path: "ClientsOld", Delimiter: "/"}
	dotted := domain.Mailbox{AccountID: 1, Path: "INBOX.Receipts", Delimiter: "."}
	flat := domain.Mailbox{AccountID: 1, Path: "Clients/Nordic"}

	assert.Equal(t, "Nordic", child.Name())
	assert.Equal(t, "Receipts", dotted.Name())
	assert.Equal(t, "Clients/Nordic", flat.Name(), "a server with no hierarchy keeps the whole path")

	assert.True(t, parent.IsAbove(child))
	assert.False(t, child.IsAbove(parent))
	assert.False(t, parent.IsAbove(sibling))
	assert.False(t, parent.IsAbove(domain.Mailbox{AccountID: 2, Path: "Clients/Nordic", Delimiter: "/"}), "another account's tree")
	assert.False(t, domain.Mailbox{AccountID: 1, Path: "Clients"}.IsAbove(child))
}
