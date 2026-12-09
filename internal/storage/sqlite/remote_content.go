package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/sqltype"
)

// RemoteContentStore keeps the senders whose mail loads remote content, and the
// messages whose remote content the person loaded.
type RemoteContentStore struct {
	db      *DB
	queries gen.Queries
}

// NewRemoteContentStore creates a RemoteContentStore on db.
func NewRemoteContentStore(db *DB, queries gen.Queries) *RemoteContentStore {
	return &RemoteContentStore{db: db, queries: queries}
}

// AllowRemoteContent keeps that the message with id loads its remote content, or returns
// domain.ErrMessageNotFound. Allowing it again keeps the first time.
func (s *RemoteContentStore) AllowRemoteContent(ctx context.Context, id domain.MessageID, at time.Time) error {
	err := s.queries.RemoteContentMessageUpsert(ctx, s.db.writer, gen.RemoteContentMessageUpsertParams{
		MessageRowid: int64(id),
		AllowedAt:    sqltype.Time(at),
	})
	if err != nil {
		if isForeignKeyError(err) {
			return domain.ErrMessageNotFound
		}

		return fmt.Errorf("allow remote content: %w", err)
	}

	return nil
}

// TrustSender keeps sender as trusted. Trusting it again keeps the first time.
func (s *RemoteContentStore) TrustSender(ctx context.Context, sender domain.TrustedSender) error {
	err := s.queries.TrustedSenderUpsert(ctx, s.db.writer, gen.TrustedSenderUpsertParams{
		Sender:    sender.Sender,
		TrustedAt: sqltype.Time(sender.TrustedAt),
	})
	if err != nil {
		return fmt.Errorf("trust sender: %w", err)
	}

	return nil
}

// ListTrustedSenders returns the trusted senders, sorted.
func (s *RemoteContentStore) ListTrustedSenders(ctx context.Context) ([]domain.TrustedSender, error) {
	rows, err := s.queries.TrustedSenderList(ctx, s.db.reader)
	if err != nil {
		return nil, fmt.Errorf("list trusted senders: %w", err)
	}

	senders := make([]domain.TrustedSender, len(rows))
	for i, row := range rows {
		senders[i] = domain.TrustedSender{Sender: row.Sender, TrustedAt: time.Time(row.TrustedAt)}
	}

	return senders, nil
}

// DeleteTrustedSender stops trusting sender, or returns domain.ErrTrustedSenderNotFound.
func (s *RemoteContentStore) DeleteTrustedSender(ctx context.Context, sender string) error {
	n, err := s.queries.TrustedSenderDelete(ctx, s.db.writer, sender)
	if err != nil {
		return fmt.Errorf("delete trusted sender: %w", err)
	}

	if n == 0 {
		return domain.ErrTrustedSenderNotFound
	}

	return nil
}

// setRemoteContent marks the messages of the thread with threadID whose remote content
// was allowed, and those whose sender is trusted: a trusted address or domain, an
// address mail was sent to or from, or an account's own address.
func setRemoteContent(ctx context.Context, queries gen.Queries, tx *sql.Tx, threadID domain.ThreadID, messages []domain.ThreadMessage) error {
	allowed, err := queries.RemoteContentMessageListByThread(ctx, tx, int64(threadID))
	if err != nil {
		return fmt.Errorf("list remote content messages: %w", err)
	}

	trustedRows, err := queries.TrustedSenderList(ctx, tx)
	if err != nil {
		return fmt.Errorf("list trusted senders: %w", err)
	}

	accountEmails, err := queries.AccountListEmails(ctx, tx)
	if err != nil {
		return fmt.Errorf("list account emails: %w", err)
	}

	trusted := make(map[string]bool, len(trustedRows)+len(accountEmails))
	for _, row := range trustedRows {
		trusted[row.Sender] = true
	}

	for _, email := range accountEmails {
		trusted[strings.ToLower(email)] = true
	}

	var senders []string
	for _, m := range messages {
		if email := senderEmail(m.Message); email != "" && !trusted[email] {
			senders = append(senders, email)
		}
	}

	if len(senders) > 0 {
		correspondents, err := queries.MessageAddressListCorrespondents(ctx, tx, senders)
		if err != nil {
			return fmt.Errorf("list correspondents: %w", err)
		}

		for _, email := range correspondents {
			trusted[email] = true
		}
	}

	allowedIDs := make(map[domain.MessageID]bool, len(allowed))
	for _, id := range allowed {
		allowedIDs[domain.MessageID(id)] = true
	}

	chosen := make(map[string]bool, len(trustedRows))
	for _, row := range trustedRows {
		chosen[row.Sender] = true
	}

	for i := range messages {
		m := &messages[i]
		m.RemoteContentAllowed = allowedIDs[m.Message.ID]
		email := senderEmail(m.Message)
		switch {
		case email == "":
		case !m.Roles.Sent() && sentToSender(m.Message, email):
			// Mail "from" an address it was sent to, which you did not send, is the
			// usual forgery of your own address: only a sender you chose counts.
			m.SenderTrusted = domain.TrustsSender(chosen, email)
		default:
			m.SenderTrusted = domain.TrustsSender(trusted, email)
		}
	}

	return nil
}

// sentToSender reports whether message was sent to email, its sender: To, Cc, Bcc, or
// the address it was received at.
func sentToSender(message domain.Message, email string) bool {
	return slices.ContainsFunc(message.Addresses, func(a domain.Address) bool {
		return a.Kind != domain.AddressKindFrom && a.Email == email
	})
}

// senderEmail returns the first From address of message, lowercase as stored, or an
// empty string.
func senderEmail(message domain.Message) string {
	for _, a := range message.Addresses {
		if a.Kind == domain.AddressKindFrom {
			return a.Email
		}
	}

	return ""
}
