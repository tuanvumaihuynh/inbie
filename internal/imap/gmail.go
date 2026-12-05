package imap

import (
	"fmt"
	"math"
	"slices"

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
