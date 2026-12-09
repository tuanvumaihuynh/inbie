package domain

import (
	"strings"
	"time"
)

// ThreadID identifies a thread.
type ThreadID int64

// Thread groups the messages of one conversation in an account.
type Thread struct {
	ID        ThreadID
	AccountID AccountID
	// GmailThreadID is Gmail's thread ID, nil on other servers.
	GmailThreadID *int64
}

// TrashScope says which messages of a thread count: a list of mail outside the trash
// and the junk mailbox counts the thread's messages outside both, the trash counts those
// in it, and junk those in the junk mailbox.
type TrashScope int

// The trash scopes.
const (
	TrashScopeOutside TrashScope = iota
	TrashScopeOnly
	TrashScopeAll
	TrashScopeJunk
)

// Includes reports whether a message in the trash or in junk counts in the scope.
func (s TrashScope) Includes(trashed, junk bool) bool {
	switch s {
	case TrashScopeAll:
		return true
	case TrashScopeOnly:
		return trashed
	case TrashScopeJunk:
		return junk
	default:
		return !trashed && !junk
	}
}

// ThreadSummary is a thread as a row of the list shows it: the message that placed it
// in the list, and what its messages in scope add up to.
type ThreadSummary struct {
	ID        ThreadID
	AccountID AccountID
	// MessageID is the thread's newest message in the list.
	MessageID  MessageID
	Subject    string
	Snippet    string
	ReceivedAt time.Time
	// Participants are the senders, each once, in the order they first wrote.
	Participants   []Address
	MessageCount   int
	Unread         bool
	Flagged        bool
	HasAttachments bool
	// Answered and DeliveredTo are of the newest received message: whether it was
	// answered, and the address it came to, empty when unknown.
	Answered    bool
	DeliveredTo string
}

// ThreadMessage is a message of an open thread, with its body when it is stored.
type ThreadMessage struct {
	Message Message
	Roles   MessageRoles
	// Body is nil until the body is fetched.
	Body *MessageBody
	// RemoteContentAllowed is set once the person loaded the message's remote content.
	RemoteContentAllowed bool
	// SenderTrusted is set when the sender is a trusted address or in a trusted domain,
	// an address mail was sent to, or an address of the person's own.
	SenderTrusted bool
}

// subjectPrefixes are the reply and forward markers BaseSubject takes off.
var subjectPrefixes = []string{"re:", "fwd:", "fw:", "aw:", "sv:", "tr:"}

// BaseSubject returns subject without the reply and forward markers in front of it,
// such as "Re: Fwd: ".
func BaseSubject(subject string) string {
	subject = strings.TrimSpace(subject)
	for {
		cut := false
		for _, prefix := range subjectPrefixes {
			if len(subject) >= len(prefix) && strings.EqualFold(subject[:len(prefix)], prefix) {
				subject = strings.TrimSpace(subject[len(prefix):])
				cut = true

				break
			}
		}

		if !cut {
			return subject
		}
	}
}
