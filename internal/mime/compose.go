package mime

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/emersion/go-message/mail"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// ComposeParams is a plain-text message to write. Message IDs are without angle
// brackets, as ParseHeader returns them.
type ComposeParams struct {
	From       domain.Address
	To         []domain.Address
	Cc         []domain.Address
	Subject    string
	Body       string
	Date       time.Time
	MessageID  string
	InReplyTo  *string
	References []string
}

// Compose writes a plain-text message in UTF-8. Bcc never goes in the header; the
// sender gives those addresses to the server alone.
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

	h.SetContentType("text/plain", map[string]string{"charset": "utf-8"})

	var buf bytes.Buffer
	w, err := mail.CreateSingleInlineWriter(&buf, h)
	if err != nil {
		return nil, fmt.Errorf("write header: %w", err)
	}

	body := strings.ReplaceAll(strings.ReplaceAll(params.Body, "\r\n", "\n"), "\n", "\r\n")
	if _, err := w.Write([]byte(body)); err != nil {
		return nil, fmt.Errorf("write body: %w", err)
	}

	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("close body: %w", err)
	}

	return buf.Bytes(), nil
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
