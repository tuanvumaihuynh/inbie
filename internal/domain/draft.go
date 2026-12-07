package domain

import "time"

// DraftKind is what a draft becomes when it is sent.
type DraftKind string

// The kinds of draft. A reply covers a reply to all.
const (
	DraftKindNew     DraftKind = "new"
	DraftKindReply   DraftKind = "reply"
	DraftKindForward DraftKind = "forward"
)

// Draft is a message being written, kept in its account's Drafts mailbox. Its ID is the
// ID of the message that holds it, which every save keeps.
type Draft struct {
	ID        MessageID
	AccountID AccountID
	Kind      DraftKind
	// Answers is the message a reply answers or a forward passes on, nil for a new
	// message or when that message is gone.
	Answers *MessageID
}

// PlaceholderUID is the UID a draft's message has locally until the server holds its
// latest version. It is negative, so it never matches a server's UID, and far from the
// placeholders of pending moves.
func (d Draft) PlaceholderUID() int64 {
	return -int64(d.ID)
}

// DraftVersion is a version of a draft to keep: the message the Drafts view lists, its
// body, and the whole message the server gets.
type DraftVersion struct {
	// ID is the draft the version replaces, nil for a new draft.
	ID      *MessageID
	Kind    DraftKind
	Answers *MessageID
	// Message is the draft's message; its ID and thread are the store's to set.
	Message Message
	Body    MessageBody
	// MailboxID is the mailbox that lists the draft until the server has it: the Drafts
	// mailbox, or All Mail on Gmail.
	MailboxID MailboxID
	Raw       []byte
	SavedAt   time.Time
}

// SavedDraft is the draft a version was kept as, and the threads that changed.
type SavedDraft struct {
	Draft   Draft
	Threads []ThreadID
}

// DraftUpload is the latest version of a draft, waiting to reach the server.
type DraftUpload struct {
	MessageID MessageID
	AccountID AccountID
	Version   int64
	Raw       []byte
	// MessageIDHeader is the version's Message-ID, which finds it on the server.
	MessageIDHeader string
}

// DraftUploaded is where the server put a draft's version: its location in the mailbox
// that lists it, nil when it could not be found, and its Gmail message ID.
type DraftUploaded struct {
	Upload         DraftUpload
	MailboxID      MailboxID
	Location       *Location
	GmailMessageID *int64
}

// DraftRemoval is a version of a draft to delete from the server's Drafts mailbox,
// found by its Message-ID.
type DraftRemoval struct {
	ID              int64
	AccountID       AccountID
	MessageIDHeader string
}
