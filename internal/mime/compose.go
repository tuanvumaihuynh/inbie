package mime

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-message/mail"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// ComposeParams is a plain-text message to write, with its attachments. Message IDs are
// without angle brackets, as ParseHeader returns them. Bcc goes in the header, so only a
// draft sets it; a message to send gives those addresses to the server alone.
type ComposeParams struct {
	From        domain.Address
	To          []domain.Address
	Cc          []domain.Address
	Bcc         []domain.Address
	Subject     string
	Body        string
	Date        time.Time
	MessageID   string
	InReplyTo   *string
	References  []string
	Attachments []ComposeAttachment
}

// ComposeAttachment is a file a message carries.
type ComposeAttachment struct {
	Name     string
	MIMEType string
	Data     []byte
}

// ComposedPart returns the IMAP part number of the attachment at index i of a composed
// message: the text is part 1, and the attachments follow it.
func ComposedPart(i int) string {
	return strconv.Itoa(i + 2)
}

// Compose writes a plain-text message in UTF-8. With attachments it is multipart/mixed:
// the text first, then each file in base64.
func Compose(params ComposeParams) ([]byte, error) {
	var h mail.Header
	h.SetDate(params.Date)
	h.SetAddressList("From", mailAddresses([]domain.Address{params.From}))
	if len(params.To) > 0 {
		h.SetAddressList("To", mailAddresses(params.To))
	}

	if len(params.Cc) > 0 {
		h.SetAddressList("Cc", mailAddresses(params.Cc))
	}

	h.SetSubject(params.Subject)
	h.SetMessageID(params.MessageID)
	if params.InReplyTo != nil {
		h.SetMsgIDList("In-Reply-To", []string{*params.InReplyTo})
	}

	if len(params.References) > 0 {
		h.SetMsgIDList("References", params.References)
	}

	if len(params.Bcc) > 0 {
		h.SetAddressList("Bcc", mailAddresses(params.Bcc))
	}

	var buf bytes.Buffer
	if len(params.Attachments) == 0 {
		h.SetContentType("text/plain", map[string]string{"charset": "utf-8"})
		w, err := mail.CreateSingleInlineWriter(&buf, h)
		if err != nil {
			return nil, fmt.Errorf("write header: %w", err)
		}

		if err := writeText(w, params.Body); err != nil {
			return nil, err
		}

		return buf.Bytes(), nil
	}

	w, err := mail.CreateWriter(&buf, h)
	if err != nil {
		return nil, fmt.Errorf("write header: %w", err)
	}

	var text mail.InlineHeader
	text.SetContentType("text/plain", map[string]string{"charset": "utf-8"})
	tw, err := w.CreateSingleInline(text)
	if err != nil {
		return nil, fmt.Errorf("write text header: %w", err)
	}

	if err := writeText(tw, params.Body); err != nil {
		return nil, err
	}

	for _, a := range params.Attachments {
		if err := writeAttachment(w, a); err != nil {
			return nil, err
		}
	}

	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("close message: %w", err)
	}

	return buf.Bytes(), nil
}

func writeText(w io.WriteCloser, text string) error {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	if _, err := w.Write([]byte(text)); err != nil {
		return fmt.Errorf("write body: %w", err)
	}

	if err := w.Close(); err != nil {
		return fmt.Errorf("close body: %w", err)
	}

	return nil
}

// writeAttachment writes a file in base64. Its name goes in Content-Disposition as RFC
// 2231 says, and in Content-Type as an encoded word for apps that read only that.
func writeAttachment(w *mail.Writer, a ComposeAttachment) error {
	var h mail.AttachmentHeader
	h.SetContentType(a.MIMEType, map[string]string{"name": a.Name})
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": a.Name}))
	h.Set("Content-Transfer-Encoding", "base64")

	aw, err := w.CreateAttachment(h)
	if err != nil {
		return fmt.Errorf("write attachment header: %w", err)
	}

	if _, err := aw.Write(a.Data); err != nil {
		return fmt.Errorf("write attachment %q: %w", a.Name, err)
	}

	if err := aw.Close(); err != nil {
		return fmt.Errorf("close attachment %q: %w", a.Name, err)
	}

	return nil
}

// NewMessageID returns a new Message-ID at the domain of the sender's address.
func NewMessageID(from string) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}

	host := "inbie.local"
	if _, d, ok := strings.Cut(from, "@"); ok && d != "" {
		host = d
	}

	return hex.EncodeToString(b) + "@" + host, nil
}

func mailAddresses(addresses []domain.Address) []*mail.Address {
	out := make([]*mail.Address, len(addresses))
	for i, a := range addresses {
		out[i] = &mail.Address{Name: a.Name, Address: a.Email}
	}

	return out
}
