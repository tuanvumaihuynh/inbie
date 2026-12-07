package domain

import (
	"slices"
	"strings"
	"time"
)

// MailboxID identifies a mailbox.
type MailboxID int64

// MailboxRole is what a mailbox is for, from the server's SPECIAL-USE attributes.
type MailboxRole string

// The mailbox roles.
const (
	MailboxRoleInbox   MailboxRole = "inbox"
	MailboxRoleSent    MailboxRole = "sent"
	MailboxRoleDrafts  MailboxRole = "drafts"
	MailboxRoleArchive MailboxRole = "archive"
	MailboxRoleTrash   MailboxRole = "trash"
	MailboxRoleAll     MailboxRole = "all"
	MailboxRoleJunk    MailboxRole = "junk"
)

// Mailbox is an IMAP folder of an account and how far it is synced.
type Mailbox struct {
	ID        MailboxID
	AccountID AccountID
	Path      string
	// Delimiter separates the levels of Path, empty when the server keeps a flat list.
	Delimiter string
	// Role is nil for a folder or a Gmail label.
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

// Junk reports whether the message is in the junk mailbox.
func (r MessageRoles) Junk() bool {
	return slices.Contains(r, MailboxRoleJunk)
}

// Sent reports whether the message is mail the person sent or drafted.
func (r MessageRoles) Sent() bool {
	return slices.Contains(r, MailboxRoleSent) || slices.Contains(r, MailboxRoleDrafts)
}

// Name returns the last level of the mailbox's path.
func (m Mailbox) Name() string {
	if m.Delimiter == "" {
		return m.Path
	}

	return m.Path[strings.LastIndex(m.Path, m.Delimiter)+len(m.Delimiter):]
}

// IsAbove reports whether other sits somewhere below the mailbox in its account's tree.
func (m Mailbox) IsAbove(other Mailbox) bool {
	return m.AccountID == other.AccountID && m.Delimiter != "" && strings.HasPrefix(other.Path, m.Path+m.Delimiter)
}

// MailboxCount is how many threads a mailbox's list shows, and how many of them have
// unread mail there.
type MailboxCount struct {
	MailboxID MailboxID
	Threads   int
	Unread    int
}

// MailboxSummary is a mailbox as the sidebar lists it.
type MailboxSummary struct {
	Mailbox Mailbox
	// ParentID is the closest mailbox above it, nil at the top.
	ParentID *MailboxID
	Threads  int
	Unread   int
}
