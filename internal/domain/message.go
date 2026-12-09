package domain

import (
	"math"
	"slices"
	"strings"
	"time"
)

// MessageID identifies a message and sorts messages by the second the server received
// them: that second since 1970 times 2^20, plus a sequence number within the second.
type MessageID int64

const messageIDSeqBits = 20

// MessageIDsPerSecond is how many messages one receive second holds.
const MessageIDsPerSecond = 1 << messageIDSeqBits

// The receive times a MessageID can hold, about 278,000 years either side of 1970.
var (
	MinMessageTime = time.Unix(math.MinInt64>>messageIDSeqBits, 0).UTC()
	MaxMessageTime = time.Unix(math.MaxInt64>>messageIDSeqBits, 999_999_999).UTC()
)

// MessageIDRange holds the IDs from First to Last, both included.
type MessageIDRange struct {
	First MessageID
	Last  MessageID
}

// MessageIDsAt returns the IDs of mail received in the second of t, or false when t is
// before MinMessageTime or after MaxMessageTime.
func MessageIDsAt(t time.Time) (MessageIDRange, bool) {
	if t.Before(MinMessageTime) || t.After(MaxMessageTime) {
		return MessageIDRange{}, false
	}

	first := MessageID(t.Unix() << messageIDSeqBits)

	return MessageIDRange{First: first, Last: first + MessageIDsPerSecond - 1}, true
}

// Time returns the second the ID was made from.
func (id MessageID) Time() time.Time {
	return time.Unix(int64(id)>>messageIDSeqBits, 0).UTC()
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
	AccountID AccountID
	ThreadID  ThreadID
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
	// GmailLabels are the names of the message's own Gmail labels, nil on other servers.
	GmailLabels []string
	// SentAt is the Date header, nil when it is missing or unreadable.
	SentAt         *time.Time
	ReceivedAt     time.Time
	Size           int64
	Flags          MessageFlags
	HasAttachments bool
}

// MessageFlags are the IMAP flags Inbie keeps.
type MessageFlags struct {
	Seen     bool
	Flagged  bool
	Answered bool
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
	// Attachments are the message's files and the parts its HTML shows inline, in
	// message order.
	Attachments []Attachment
	// HTML is the text/html part, nil when the message has none.
	HTML *string
}

// AttachmentNames returns the file names of the attachments that are files, as search
// indexes them.
func (b MessageBody) AttachmentNames() []string {
	var names []string
	for _, a := range b.Attachments {
		if !a.Inline && a.Name != "" {
			names = append(names, a.Name)
		}
	}

	return names
}

// Attachment is a file a message carries, or a part its HTML shows inline.
type Attachment struct {
	MessageID MessageID
	// Part is the IMAP part number, such as 2 or 1.2, which names the attachment in its
	// message.
	Part string
	// Name is the file name, empty when the part names none.
	Name     string
	MIMEType string
	// Size is about how many bytes the file has, from the size of its encoded part.
	Size int64
	// ContentID is the Content-ID without angle brackets, nil when the part has none.
	ContentID *string
	// Inline is set for a part the HTML shows, such as an image in a signature.
	Inline bool
}

// Location is where a message lives on the server.
type Location struct {
	MailboxID MailboxID
	UID       int64
	MessageID MessageID
}

// LocatedMessage is a message fetched from a mailbox, with the UID it has there.
type LocatedMessage struct {
	Message Message
	UID     int64
	// GmailThreadID is Gmail's thread ID, nil on other servers.
	GmailThreadID *int64
}

// MessageState is what can change on a message a mailbox already holds: its flags, and
// the roles Gmail's labels give it.
type MessageState struct {
	UID        int64
	Flags      MessageFlags
	LabelRoles []MailboxRole
	// GmailLabels are the names of the message's own Gmail labels, nil on other servers.
	GmailLabels []string
}

// DeletedMessages are the messages a cleanup deleted, and the threads that lost them.
type DeletedMessages struct {
	Messages []MessageID
	Threads  []ThreadID
}

// MissingBodyFilter selects an account's messages that have no body yet, newest first.
type MissingBodyFilter struct {
	AccountID AccountID
	// Before keeps messages older than that message, for the next page.
	Before *MessageID
	Limit  int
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
	// NotColumnWords must not start any word of their column.
	NotColumnWords []ColumnWord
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
	// in the trash or the junk mailbox is left out unless Role is that role or Anywhere
	// is set.
	Role *MailboxRole
	// MailboxID keeps mail in that mailbox, or with that Gmail label.
	MailboxID *MailboxID
	Anywhere  bool
	// DeliveredTo keeps mail received at an address it covers, such as a Space's.
	DeliveredTo *DeliveredToFilter
	// After keeps mail received at or after it, and Before mail received before it.
	After  *time.Time
	Before *time.Time
	// Cursor keeps mail older than that message, for the next page.
	Cursor *MessageID
	// Since keeps that message and newer mail.
	Since *MessageID
	// ThreadIDs keeps mail of those threads. The result then holds each thread's newest
	// match only.
	ThreadIDs []ThreadID
	Limit     int
}

// TrashScope returns which messages of a thread count when the thread shows in the
// list filter selects.
func (f SearchFilter) TrashScope() TrashScope {
	switch {
	case f.Anywhere:
		return TrashScopeAll
	case f.Role != nil && *f.Role == MailboxRoleTrash:
		return TrashScopeOnly
	case f.Role != nil && *f.Role == MailboxRoleJunk:
		return TrashScopeJunk
	default:
		return TrashScopeOutside
	}
}

// DeliveredToFilter covers the addresses in Addresses, and every address in one of
// Domains except those in Except. Addresses and domains are lowercased.
type DeliveredToFilter struct {
	Addresses []string
	Domains   []string
	Except    []string
}

// Covers reports whether the filter covers the lowercased address.
func (f DeliveredToFilter) Covers(address string) bool {
	if slices.Contains(f.Addresses, address) {
		return true
	}

	at := strings.LastIndexByte(address, '@')

	return at >= 0 && slices.Contains(f.Domains, address[at+1:]) && !slices.Contains(f.Except, address)
}

// Union returns the filter that covers every address f or other covers. An address
// one filter leaves out of its domains stays out only when neither filter covers it.
func (f DeliveredToFilter) Union(other DeliveredToFilter) DeliveredToFilter {
	res := DeliveredToFilter{
		Addresses: union(f.Addresses, other.Addresses),
		Domains:   union(f.Domains, other.Domains),
	}

	for _, address := range union(f.Except, other.Except) {
		if !f.Covers(address) && !other.Covers(address) {
			res.Except = append(res.Except, address)
		}
	}

	return res
}

// union returns the items of a and b, without repeats, in their first order.
func union(a, b []string) []string {
	var res []string
	for _, s := range slices.Concat(a, b) {
		if !slices.Contains(res, s) {
			res = append(res, s)
		}
	}

	return res
}

// ReceivedAddress is an address mail was received at: how many messages came to it, and
// when the newest did.
type ReceivedAddress struct {
	Email          string
	MessageCount   int
	LastReceivedAt time.Time
}

// MessageMatch is a message a search found, and its thread.
type MessageMatch struct {
	ID       MessageID
	ThreadID ThreadID
}
