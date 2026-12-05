package domain

import "time"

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
