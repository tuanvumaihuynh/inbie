package domain

import (
	"slices"
	"time"
)

// MailboxID identifies a mailbox.
type MailboxID int64

// MailboxRole is what a mailbox is for, from the server's SPECIAL-USE attributes.
type MailboxRole string

// The mailbox roles. Junk is not synced.
const (
	MailboxRoleInbox   MailboxRole = "inbox"
	MailboxRoleSent    MailboxRole = "sent"
	MailboxRoleDrafts  MailboxRole = "drafts"
	MailboxRoleArchive MailboxRole = "archive"
	MailboxRoleTrash   MailboxRole = "trash"
	MailboxRoleAll     MailboxRole = "all"
)

// Mailbox is an IMAP folder of an account and how far it is synced.
type Mailbox struct {
	ID        MailboxID
	AccountID AccountID
	Path      string
	// Role is nil for a folder with no special use.
	Role          *MailboxRole
	UIDValidity   int64
	UIDNext       int64
	HighestModSeq int64
	// OldestSyncedUID is the lowest UID the first sync has stored, nil before it starts.
	OldestSyncedUID *int64
	// SyncedAt is when the first sync finished, nil until then.
	SyncedAt *time.Time
}

// rolePrecedence orders the roles a message shows under outside the trash. All Mail
// stands in for an archive.
var rolePrecedence = []MailboxRole{MailboxRoleInbox, MailboxRoleDrafts, MailboxRoleSent, MailboxRoleArchive, MailboxRoleAll}

// MessageRoles are every role a message has, from Gmail's labels and from the
// mailboxes that hold it.
type MessageRoles []MailboxRole

// Shown returns the role the message shows under outside the trash: inbox, drafts,
// sent, then archive. It is nil for mail only in folders with no role.
func (r MessageRoles) Shown() *MailboxRole {
	for _, role := range rolePrecedence {
		if slices.Contains(r, role) {
			if role == MailboxRoleAll {
				role = MailboxRoleArchive
			}

			return &role
		}
	}

	return nil
}

// Trashed reports whether the message is in the trash.
func (r MessageRoles) Trashed() bool {
	return slices.Contains(r, MailboxRoleTrash)
}

// Sent reports whether the message is mail the person sent or drafted.
func (r MessageRoles) Sent() bool {
	return slices.Contains(r, MailboxRoleSent) || slices.Contains(r, MailboxRoleDrafts)
}
