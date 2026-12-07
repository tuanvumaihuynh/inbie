package imap

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf16"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// GmailItems are Gmail's own fetch items of a message.
type GmailItems struct {
	// MessageID is the same in every mailbox that shows the message.
	MessageID int64
	ThreadID  int64
	// Labels are the message's labels; system labels start with a backslash, such as
	// \Inbox.
	Labels []string
}

// SupportsGmail reports whether the server has Gmail's extensions: the X-GM-* fetch
// items and search key.
func (c *Client) SupportsGmail() bool {
	return c.client.Caps().Has(goimap.CapGmailExt1)
}

func gmailItemsFromBuffer(buf *imapclient.FetchMessageBuffer) (*GmailItems, error) {
	if buf.GmailMsgID > math.MaxInt64 || buf.GmailThrID > math.MaxInt64 {
		return nil, fmt.Errorf("gmail ids of uid %d do not fit 63 bits", buf.UID)
	}

	labels := buf.GmailLabels
	if labels == nil {
		labels = []string{}
	}

	return &GmailItems{
		MessageID: int64(buf.GmailMsgID),
		ThreadID:  int64(buf.GmailThrID),
		Labels:    labels,
	}, nil
}

var gmailLabelRoles = map[string]domain.MailboxRole{
	`\Inbox`: domain.MailboxRoleInbox,
	`\Sent`:  domain.MailboxRoleSent,
	`\Draft`: domain.MailboxRoleDrafts,
}

// GmailLabelRoles returns the mailbox roles Gmail's system labels give a message, in
// label order.
func GmailLabelRoles(labels []string) []domain.MailboxRole {
	roles := []domain.MailboxRole{}
	for _, label := range labels {
		role, ok := gmailLabelRoles[label]
		if !ok {
			continue
		}

		if !slices.Contains(roles, role) {
			roles = append(roles, role)
		}
	}

	return roles
}

// GmailUserLabels returns the names of the person's own labels among a message's Gmail
// labels, as the mailbox list names them: the system labels are left out, and the
// modified UTF-7 Gmail writes other names in is decoded. A name that is not valid UTF-7
// stays as it came.
func GmailUserLabels(labels []string) []string {
	names := []string{}
	for _, label := range labels {
		if strings.HasPrefix(label, `\`) {
			continue
		}

		if decoded, ok := decodeModifiedUTF7(label); ok {
			label = decoded
		}

		if !slices.Contains(names, label) {
			names = append(names, label)
		}
	}

	return names
}

// encodeGmailLabel writes a label name for STORE: a system label stays as it is, and
// another goes in modified UTF-7, as mailbox names do.
func encodeGmailLabel(label string) string {
	if strings.HasPrefix(label, `\`) {
		return label
	}

	return encodeModifiedUTF7(label)
}

// modifiedBase64 is the base64 of modified UTF-7, with a comma for the slash and no
// padding (RFC 3501, section 5.1.3).
var modifiedBase64 = base64.NewEncoding("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+,").WithPadding(base64.NoPadding)

func decodeModifiedUTF7(s string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c > 0x7e {
			return "", false
		}

		if c != '&' {
			b.WriteByte(c)

			continue
		}

		end := strings.IndexByte(s[i+1:], '-')
		if end < 0 {
			return "", false
		}

		encoded := s[i+1 : i+1+end]
		i += end + 1
		if encoded == "" {
			b.WriteByte('&')

			continue
		}

		raw, err := modifiedBase64.DecodeString(encoded)
		if err != nil || len(raw)%2 != 0 {
			return "", false
		}

		units := make([]uint16, len(raw)/2)
		for j := range units {
			units[j] = binary.BigEndian.Uint16(raw[2*j:])
		}

		b.WriteString(string(utf16.Decode(units)))
	}

	return b.String(), true
}

func encodeModifiedUTF7(s string) string {
	var (
		b       strings.Builder
		pending []rune
	)
	flush := func() {
		if len(pending) == 0 {
			return
		}

		units := utf16.Encode(pending)
		raw := make([]byte, 0, 2*len(units))
		for _, u := range units {
			raw = binary.BigEndian.AppendUint16(raw, u)
		}

		b.WriteString("&" + modifiedBase64.EncodeToString(raw) + "-")
		pending = pending[:0]
	}

	for _, r := range s {
		switch {
		case r == '&':
			flush()
			b.WriteString("&-")
		case r >= 0x20 && r <= 0x7e:
			flush()
			b.WriteRune(r)
		default:
			pending = append(pending, r)
		}
	}

	flush()

	return b.String()
}
