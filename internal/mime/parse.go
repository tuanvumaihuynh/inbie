package mime

import (
	"bufio"
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-message"
	"github.com/emersion/go-message/mail"
	"github.com/emersion/go-message/textproto"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// HeaderFields are the header fields ParseHeader reads besides the envelope.
var HeaderFields = []string{"References", "Delivered-To", "X-Original-To"}

// Address is a mailbox in an envelope.
type Address struct {
	Name  string
	Email string
}

// Envelope is the part of a message's header the IMAP server parses: the subject,
// the date, the addresses, and the message IDs without angle brackets.
type Envelope struct {
	// Date is the Date header, zero when it is missing or unreadable.
	Date      time.Time
	Subject   string
	From      []Address
	To        []Address
	Cc        []Address
	Bcc       []Address
	InReplyTo []string
	MessageID string
}

// ParseHeader turns a message's envelope and the raw HeaderFields of its header into
// the message's subject, addresses, message IDs, and send time. The receiving address
// is the earliest Delivered-To, then X-Original-To, then the first To.
func ParseHeader(envelope Envelope, fields []byte) (domain.Message, error) {
	header, err := textproto.ReadHeader(bufio.NewReader(bytes.NewReader(withHeaderEnd(fields))))
	if err != nil {
		return domain.Message{}, fmt.Errorf("read header fields: %w", err)
	}

	h := mail.Header{Header: message.Header{Header: header}}
	message := domain.Message{
		Subject:   envelope.Subject,
		Addresses: envelopeAddresses(envelope),
	}

	if envelope.MessageID != "" {
		id := envelope.MessageID
		message.MessageIDHeader = &id
	}

	if len(envelope.InReplyTo) > 0 {
		id := envelope.InReplyTo[0]
		message.InReplyTo = &id
	}

	if !envelope.Date.IsZero() {
		sent := envelope.Date.UTC()
		message.SentAt = &sent
	}

	// A malformed References field leaves the message without them rather than failing.
	if refs, err := h.MsgIDList("References"); err == nil {
		message.References = refs
	}

	if to, ok := receivingAddress(h, envelope); ok {
		message.Addresses = append(message.Addresses, domain.Address{Kind: domain.AddressKindDeliveredTo, Email: to})
	}

	return message, nil
}

// withHeaderEnd makes sure the header ends with an empty line, which the reader needs.
func withHeaderEnd(fields []byte) []byte {
	trimmed := bytes.TrimRight(fields, "\r\n")
	if len(trimmed) == 0 {
		return []byte("\r\n")
	}

	return append(trimmed[:len(trimmed):len(trimmed)], "\r\n\r\n"...)
}

func envelopeAddresses(envelope Envelope) []domain.Address {
	var addresses []domain.Address
	for _, list := range []struct {
		kind      domain.AddressKind
		addresses []Address
	}{
		{domain.AddressKindFrom, envelope.From},
		{domain.AddressKindTo, envelope.To},
		{domain.AddressKindCc, envelope.Cc},
		{domain.AddressKindBcc, envelope.Bcc},
	} {
		for _, a := range list.addresses {
			if a.Email == "" {
				continue
			}

			addresses = append(addresses, domain.Address{
				Kind:  list.kind,
				Email: strings.ToLower(a.Email),
				Name:  strings.TrimSpace(a.Name),
			})
		}
	}

	return addresses
}

// receivingAddress returns the address the mail came to. Each delivery adds a
// Delivered-To above the earlier ones, so the last one is the address the sender used
// before any forwarding.
func receivingAddress(h mail.Header, envelope Envelope) (string, bool) {
	delivered := h.Values("Delivered-To")
	for i := len(delivered) - 1; i >= 0; i-- {
		if email, ok := parseAddrSpec(delivered[i]); ok {
			return email, true
		}
	}

	for _, v := range h.Values("X-Original-To") {
		if email, ok := parseAddrSpec(v); ok {
			return email, true
		}
	}

	for _, a := range envelope.To {
		if a.Email != "" {
			return strings.ToLower(a.Email), true
		}
	}

	return "", false
}

func parseAddrSpec(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", false
	}

	if addr, err := mail.ParseAddress(v); err == nil {
		return strings.ToLower(addr.Address), true
	}

	v = strings.Trim(v, "<>")
	if strings.Count(v, "@") != 1 || strings.ContainsAny(v, " \t,;") {
		return "", false
	}

	return strings.ToLower(v), true
}

// Part is one node of a message's MIME structure, as the server describes it.
type Part struct {
	// Path is the IMAP part number: [1, 2] is part 1.2. A message that is not multipart
	// has one part, [1].
	Path []int
	// MediaType is lowercased, such as text/plain or multipart/alternative.
	MediaType string
	// Params are the Content-Type parameters, with lowercased keys.
	Params map[string]string
	// Encoding is the lowercased Content-Transfer-Encoding.
	Encoding string
	// Disposition is the lowercased Content-Disposition value, empty when missing.
	Disposition string
	Filename    string
	// ContentID is the Content-ID without angle brackets, empty when the part has none.
	ContentID string
	Size      int64
	Parts     []Part
}

// IsMultipart reports whether the part holds other parts.
func (p Part) IsMultipart() bool {
	return strings.HasPrefix(p.MediaType, "multipart/")
}

// TextParts returns the parts that hold the message's own text: its text/plain and
// text/html parts that are not attachments. Attachments stay on the server.
func (p Part) TextParts() []Part {
	var parts []Part
	p.collectText(false, &parts)

	return parts
}

func (p Part) collectText(inRelated bool, out *[]Part) {
	if p.IsMultipart() {
		related := p.MediaType == "multipart/related"
		for _, child := range p.Parts {
			child.collectText(related, out)
		}

		return
	}

	if p.MediaType != "text/plain" && p.MediaType != "text/html" {
		return
	}

	if p.isAttachment(inRelated) {
		return
	}

	*out = append(*out, p)
}

// Attachments returns the message's attachments and the parts its HTML shows inline,
// in order: every part that is not multipart and not the message's text. The
// MessageID of each is left for the caller.
func (p Part) Attachments() []domain.Attachment {
	var attachments []domain.Attachment
	p.collectAttachments(false, &attachments)

	return attachments
}

func (p Part) collectAttachments(inRelated bool, out *[]domain.Attachment) {
	if p.IsMultipart() {
		related := p.MediaType == "multipart/related"
		for _, child := range p.Parts {
			child.collectAttachments(related, out)
		}

		return
	}

	attachment := p.isAttachment(inRelated)
	if !attachment && !inRelated && p.ContentID == "" {
		return
	}

	if !attachment && (p.MediaType == "text/plain" || p.MediaType == "text/html") {
		return
	}

	a := domain.Attachment{
		Part:     partNumber(p.Path),
		Name:     p.Filename,
		MIMEType: p.MediaType,
		Size:     decodedSize(p.Encoding, p.Size),
		Inline:   !attachment,
	}
	if p.ContentID != "" {
		a.ContentID = &p.ContentID
	}

	*out = append(*out, a)
}

// partNumber writes an IMAP part number, such as 1.2.
func partNumber(path []int) string {
	parts := make([]string, len(path))
	for i, n := range path {
		parts[i] = strconv.Itoa(n)
	}

	return strings.Join(parts, ".")
}

// ParsePartNumber reads an IMAP part number such as 1.2, or returns false.
func ParsePartNumber(number string) ([]int, bool) {
	fields := strings.Split(number, ".")
	path := make([]int, len(fields))
	for i, f := range fields {
		n, err := strconv.Atoi(f)
		if err != nil || n <= 0 || strconv.Itoa(n) != f {
			return nil, false
		}

		path[i] = n
	}

	return path, true
}

// decodedSize estimates a part's size once its transfer encoding is undone: base64
// puts 57 bytes in each line of 76 characters and a line break.
func decodedSize(encoding string, size int64) int64 {
	if encoding == "base64" {
		return size * 57 / 78
	}

	return size
}

// HasAttachments reports whether the message carries an attachment.
func (p Part) HasAttachments() bool {
	return p.hasAttachments(false)
}

func (p Part) hasAttachments(inRelated bool) bool {
	if !p.IsMultipart() {
		return p.isAttachment(inRelated)
	}

	related := p.MediaType == "multipart/related"
	for _, child := range p.Parts {
		if child.hasAttachments(related) {
			return true
		}
	}

	return false
}

// isAttachment reports whether a single part is a file rather than the message's text.
// An inline part of multipart/related, such as a logo in a signature, is part of the
// HTML, not a file.
func (p Part) isAttachment(inRelated bool) bool {
	if p.IsMultipart() {
		return false
	}

	switch p.Disposition {
	case "attachment":
		return true
	case "inline":
		return p.Filename != "" && !inRelated
	}

	if p.Filename != "" {
		return !inRelated
	}

	return !strings.HasPrefix(p.MediaType, "text/") && p.MediaType != "message/delivery-status" && !inRelated
}

// Find returns the part at path, an IMAP part number, or false.
func (p Part) Find(path []int) (Part, bool) {
	if slices.Equal(p.Path, path) && !p.IsMultipart() {
		return p, true
	}

	for _, child := range p.Parts {
		if found, ok := child.Find(path); ok {
			return found, true
		}
	}

	return Part{}, false
}
