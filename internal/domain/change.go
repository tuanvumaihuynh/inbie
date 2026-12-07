package domain

// ChangeKind is what a local write changes on the server.
type ChangeKind string

// The kinds of change. ChangeKindInbox adds or removes Gmail's \Inbox label, and
// ChangeKindLabel one of the person's Gmail labels.
const (
	ChangeKindSeen     ChangeKind = "seen"
	ChangeKindFlagged  ChangeKind = "flagged"
	ChangeKindAnswered ChangeKind = "answered"
	ChangeKindInbox    ChangeKind = "inbox"
	ChangeKindMove     ChangeKind = "move"
	ChangeKindLabel    ChangeKind = "label"
)

// PendingChange is a local write the server has not taken yet. A message has at most
// one change of each kind, and one per label; a later write of the same kind replaces
// its value or target and raises its version.
type PendingChange struct {
	ID        int64
	AccountID AccountID
	MessageID MessageID
	Kind      ChangeKind
	// Value is the state a flag or a label should have; unused by a move.
	Value bool
	// From is where a move takes the message from on the server.
	From Location
	// To is the mailbox a move puts the message in, or the label mailbox a label change
	// adds or removes. When a move's To is From's mailbox, the move was undone before it
	// ran.
	To      MailboxID
	Version int64
}

// PlaceholderUID is the UID a moved message has locally until the server names its new
// one. It is negative, so it never matches a server's UID, and above
// DraftPlaceholderMax, so it never matches a draft's placeholder.
func (c PendingChange) PlaceholderUID() int64 {
	return -c.ID
}

// ChangeResult is what the server did with a pending change.
type ChangeResult struct {
	// MovedTo is where a move put the message: its mailbox and new UID. Nil when the
	// server did not name the new UID.
	MovedTo *Location
}

// MovedMessage is a message an archive, a delete, a move or a junk change took from
// where it was.
type MovedMessage struct {
	MessageID MessageID
	// Role is the role the message showed under, nil for a folder with no role.
	Role *MailboxRole
	// MailboxID is the mailbox it left; nil when only Gmail labels changed.
	MailboxID *MailboxID
	// LabelID is the Gmail label it gained, nil when it gained none.
	LabelID *MailboxID
}

// Move is what an archive, a delete, a move or a junk change did, for an undo.
type Move []MovedMessage

// LocalChange is what a local write changed: the threads to show again, the accounts
// whose pending changes wait for the server, and, for a write that moves mail, the move
// an undo takes back.
type LocalChange struct {
	Threads  []ThreadID
	Accounts []AccountID
	Move     Move
}

// NewestReceived returns the index of the newest message of a thread, oldest first,
// that is not mail the person sent or drafted; the newest message when all are; and -1
// for none.
func NewestReceived(roles []MessageRoles) int {
	for i := len(roles) - 1; i >= 0; i-- {
		if !roles[i].Sent() {
			return i
		}
	}

	return len(roles) - 1
}

// CompletedChange is what recording a change the server took changed locally: the
// threads to show again, and whether a message may have lost its last location.
type CompletedChange struct {
	Threads []ThreadID
	Orphans bool
}
