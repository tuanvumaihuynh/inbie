package domain

import (
	"strings"
	"time"
	"uuid"
)

// MessageID identifies a message and sorts messages by the time the server received
// them: that time in Unix milliseconds, shifted left 8 bits, plus a sequence number.
type MessageID int64

const messageIDSeqBits = 8

// The receive times a MessageID can hold. Mail received earlier takes MinMessageTime,
// and mail received later takes MaxMessageTime.
var (
	MinMessageTime = time.Unix(0, 0).UTC()
	MaxMessageTime = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
)

// FirstMessageID returns the lowest ID of mail received at t.
func FirstMessageID(t time.Time) MessageID {
	return MessageID(clampMessageTime(t).UnixMilli() << messageIDSeqBits)
}

// MessageIDRange holds the IDs from First up to, not including, End.
type MessageIDRange struct {
	First MessageID
	End   MessageID
}

// MessageIDRanges returns the IDs mail received at t may take, in order: the 256 IDs
// of its millisecond, then the IDs of the later milliseconds of its second. IMAP gives
// the receive time in whole seconds, so a busy second does not run out at 256, and
// mail of an earlier second always sorts below mail of a later one.
func MessageIDRanges(t time.Time) [2]MessageIDRange {
	t = clampMessageTime(t)
	first := FirstMessageID(t)
	millisecondEnd := first + 1<<messageIDSeqBits
	secondEnd := MessageID(t.Truncate(time.Second).Add(time.Second).UnixMilli() << messageIDSeqBits)

	return [2]MessageIDRange{
		{First: first, End: millisecondEnd},
		{First: millisecondEnd, End: secondEnd},
	}
}

func clampMessageTime(t time.Time) time.Time {
	switch {
	case t.Before(MinMessageTime):
		return MinMessageTime
	case t.After(MaxMessageTime):
		return MaxMessageTime
	default:
		return t
	}
}

// Time returns the millisecond the ID was made from.
func (id MessageID) Time() time.Time {
	return time.UnixMilli(int64(id) >> messageIDSeqBits).UTC()
}

// AddressKind is the header an address comes from.
type AddressKind string

// The address kinds. AddressKindDeliveredTo is the address the mail was received at.
const (
	AddressKindFrom        AddressKind = "from"
	AddressKindTo          AddressKind = "to"
	AddressKindCc          AddressKind = "cc"
	AddressKindBcc         AddressKind = "bcc"
	AddressKindDeliveredTo AddressKind = "delivered_to"
)

// Address is one mailbox in a message's headers.
type Address struct {
	Kind AddressKind
	// Email is lowercased.
	Email string
	Name  string
}

// Message is one email, stored once per account however many mailboxes hold it.
type Message struct {
	ID        MessageID
	AccountID uuid.UUID
	ThreadID  uuid.UUID
	// GmailMessageID is Gmail's message ID, nil on other servers.
	GmailMessageID *int64
	// MessageIDHeader is the Message-ID header, nil when the mail has none.
	MessageIDHeader *string
	InReplyTo       *string
	References      []string
	Subject         string
	// Addresses are in header order within each kind.
	Addresses []Address
	// LabelRoles are the roles Gmail's labels give the message, such as inbox and sent.
	// The message also has the role of every mailbox that holds it.
	LabelRoles []MailboxRole
	// SentAt is the Date header, nil when it is missing or unreadable.
	SentAt         *time.Time
	ReceivedAt     time.Time
	Size           int64
	Flags          MessageFlags
	HasAttachments bool
}

// MessageFlags are the IMAP flags Inbie keeps.
type MessageFlags struct {
	Seen    bool
	Flagged bool
}

// FromText returns the senders' names and addresses, as search indexes them.
func (m Message) FromText() string {
	return m.addressText(AddressKindFrom)
}

// ToText returns the recipients' names and addresses, as search indexes them: To, Cc,
// Bcc, and the address the mail was received at.
func (m Message) ToText() string {
	return m.addressText(AddressKindTo, AddressKindCc, AddressKindBcc, AddressKindDeliveredTo)
}

func (m Message) addressText(kinds ...AddressKind) string {
	var parts []string
	for _, kind := range kinds {
		for _, a := range m.Addresses {
			if a.Kind != kind {
				continue
			}

			if a.Name != "" {
				parts = append(parts, a.Name)
			}

			parts = append(parts, a.Email)
		}
	}

	return strings.Join(parts, " ")
}

// MessageBody is the text of a message, fetched after its headers.
type MessageBody struct {
	MessageID MessageID
	// Text is the plain text of the message's own words, from text/plain or from
	// text/html without tags.
	Text string
	// Quoted is the earlier mail a reply quotes, split out of the text.
	Quoted string
	// Attachments are the attachments' file names.
	Attachments []string
	// HTML is the text/html part, nil when the message has none.
	HTML *string
}

// Location is where a message lives on the server.
type Location struct {
	MailboxID uuid.UUID
	UID       int64
	MessageID MessageID
}

// SearchColumn is a part of a message that a search word can be limited to.
type SearchColumn string

// The searchable columns.
const (
	SearchColumnSubject     SearchColumn = "subject"
	SearchColumnFrom        SearchColumn = "from"
	SearchColumnTo          SearchColumn = "to"
	SearchColumnAttachments SearchColumn = "attachments"
)

// ColumnWord is a word that must start a word in one column.
type ColumnWord struct {
	Column SearchColumn
	Word   string
}

// SearchFilter selects messages, newest first. Each field that is set narrows the
// result. A word matches any word it starts, so invoice finds invoices.
type SearchFilter struct {
	// Words must each start a word of the message.
	Words []string
	// Phrases must each appear as written.
	Phrases []string
	// NotWords must not start any word of the message.
	NotWords    []string
	ColumnWords []ColumnWord
	// From holds whole addresses that must each be a sender.
	From []string
	// To holds whole addresses that must each be a recipient: To, Cc, Bcc, or the
	// address the mail was received at.
	To            []string
	HasAttachment bool
	// Seen keeps read mail when true and unread mail when false.
	Seen    *bool
	Flagged bool
	// Role keeps mail with that role, from a Gmail label or a mailbox that holds it. Mail
	// in the trash is left out unless Role is trash or Anywhere is set.
	Role     *MailboxRole
	Anywhere bool
	// After keeps mail received at or after it, and Before mail received before it.
	After  *time.Time
	Before *time.Time
	// Cursor keeps mail older than that message, for the next page.
	Cursor *MessageID
	Limit  int
}
