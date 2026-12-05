package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/sqltype"
)

// interruptedSendError is the error of a message whose send the core did not see end.
const interruptedSendError = "Inbie stopped while sending this message, so it may have left. Check Sent before you send it again."

// OutboxStore keeps the messages waiting to leave.
type OutboxStore struct {
	db      *DB
	queries gen.Queries
}

// NewOutboxStore creates an OutboxStore on db.
func NewOutboxStore(db *DB, queries gen.Queries) *OutboxStore {
	return &OutboxStore{db: db, queries: queries}
}

// outboxAddress is an address of the To header as the outbox keeps it.
type outboxAddress struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

// CreateOutboxMessage stores message and returns its new ID; message.ID, SendingAt,
// Error and Failed are ignored. It returns domain.ErrAccountNotFound when the account is
// gone.
func (s *OutboxStore) CreateOutboxMessage(ctx context.Context, message domain.OutboxMessage) (domain.OutboxID, error) {
	to := make([]outboxAddress, len(message.To))
	for i, a := range message.To {
		to[i] = outboxAddress{Email: a.Email, Name: a.Name}
	}

	toJSON, err := json.Marshal(to)
	if err != nil {
		return 0, fmt.Errorf("encode to addresses: %w", err)
	}

	id, err := s.queries.OutboxCreate(ctx, s.db.writer, gen.OutboxCreateParams{
		AccountID:           int64(message.AccountID),
		Sender:              message.From,
		ToAddresses:         string(toJSON),
		Subject:             message.Subject,
		Recipients:          strings.Join(message.Recipients, "\n"),
		Raw:                 message.Raw,
		AnswersMessageRowid: (*int64)(message.Answers),
		SendAt:              sqltype.Time(message.SendAt),
	})
	if err != nil {
		if isForeignKeyError(err) {
			return 0, domain.ErrAccountNotFound
		}

		return 0, fmt.Errorf("create outbox message: %w", err)
	}

	return domain.OutboxID(id), nil
}

// ListOutboxMessages returns every message in the outbox, the next to leave first.
func (s *OutboxStore) ListOutboxMessages(ctx context.Context) ([]domain.OutboxMessage, error) {
	rows, err := s.queries.OutboxList(ctx, s.db.reader)
	if err != nil {
		return nil, fmt.Errorf("list outbox messages: %w", err)
	}

	messages := make([]domain.OutboxMessage, 0, len(rows))
	for _, row := range rows {
		m, err := outboxMessageFromRow(row)
		if err != nil {
			return nil, err
		}

		messages = append(messages, m)
	}

	return messages, nil
}

// DeleteWaitingOutboxMessage takes the message with id out of the outbox before it
// leaves. It returns domain.ErrOutboxMessageSending once the message is being sent, and
// domain.ErrOutboxMessageNotFound when it is gone.
func (s *OutboxStore) DeleteWaitingOutboxMessage(ctx context.Context, id domain.OutboxID) error {
	n, err := s.queries.OutboxDeleteWaiting(ctx, s.db.writer, int64(id))
	if err != nil {
		return fmt.Errorf("delete outbox message: %w", err)
	}

	if n > 0 {
		return nil
	}

	if _, err := s.queries.OutboxGetByID(ctx, s.db.writer, int64(id)); err != nil {
		if isNoRowsError(err) {
			return domain.ErrOutboxMessageNotFound
		}

		return fmt.Errorf("get outbox message: %w", err)
	}

	return domain.ErrOutboxMessageSending
}

// DeleteOutboxMessage deletes the message with id, after it left.
func (s *OutboxStore) DeleteOutboxMessage(ctx context.Context, id domain.OutboxID) error {
	if err := s.queries.OutboxDelete(ctx, s.db.writer, int64(id)); err != nil {
		return fmt.Errorf("delete outbox message: %w", err)
	}

	return nil
}

// GetNextOutboxSendAt returns when the account's next message is due, or
// domain.ErrOutboxMessageNotFound when none waits.
func (s *OutboxStore) GetNextOutboxSendAt(ctx context.Context, accountID domain.AccountID) (time.Time, error) {
	at, err := s.queries.OutboxGetNextSendAt(ctx, s.db.reader, int64(accountID))
	if err != nil {
		if isNoRowsError(err) {
			return time.Time{}, domain.ErrOutboxMessageNotFound
		}

		return time.Time{}, fmt.Errorf("get next outbox send time: %w", err)
	}

	return time.Time(at), nil
}

// ClaimDueOutboxMessage marks the account's next message due at now as being sent and
// returns it, so CancelSend can no longer take it back. It returns
// domain.ErrOutboxMessageNotFound when none is due.
func (s *OutboxStore) ClaimDueOutboxMessage(ctx context.Context, accountID domain.AccountID, now time.Time) (domain.OutboxMessage, error) {
	row, err := s.queries.OutboxClaimDue(ctx, s.db.writer, gen.OutboxClaimDueParams{
		Now:       new(sqltype.Time(now)),
		AccountID: int64(accountID),
	})
	if err != nil {
		if isNoRowsError(err) {
			return domain.OutboxMessage{}, domain.ErrOutboxMessageNotFound
		}

		return domain.OutboxMessage{}, fmt.Errorf("claim outbox message: %w", err)
	}

	return outboxMessageFromRow(row)
}

// UpdateOutboxAfterError records why a send failed and when to try again.
func (s *OutboxStore) UpdateOutboxAfterError(ctx context.Context, failure domain.OutboxFailure) error {
	err := s.queries.OutboxUpdateAfterError(ctx, s.db.writer, gen.OutboxUpdateAfterErrorParams{
		ID:     int64(failure.ID),
		Error:  failure.Error,
		Failed: failure.Failed,
		SendAt: sqltype.Time(failure.RetryAt),
	})
	if err != nil {
		return fmt.Errorf("update outbox message: %w", err)
	}

	return nil
}

// FailInterruptedSends marks the messages whose send never ended, as when the core
// stopped during it, as failed: they may have left, so they are not tried again. It
// reports whether there were any.
func (s *OutboxStore) FailInterruptedSends(ctx context.Context) (bool, error) {
	n, err := s.queries.OutboxFailInterrupted(ctx, s.db.writer, interruptedSendError)
	if err != nil {
		return false, fmt.Errorf("fail interrupted sends: %w", err)
	}

	return n > 0, nil
}

func outboxMessageFromRow(row gen.Outbox) (domain.OutboxMessage, error) {
	var to []outboxAddress
	if err := json.Unmarshal([]byte(row.ToAddresses), &to); err != nil {
		return domain.OutboxMessage{}, fmt.Errorf("decode to addresses of outbox message %d: %w", row.ID, err)
	}

	m := domain.OutboxMessage{
		ID:        domain.OutboxID(row.ID),
		AccountID: domain.AccountID(row.AccountID),
		From:      row.Sender,
		Subject:   row.Subject,
		Raw:       row.Raw,
		Answers:   (*domain.MessageID)(row.AnswersMessageRowid),
		SendAt:    time.Time(row.SendAt),
		SendingAt: (*time.Time)(row.SendingAt),
		Error:     row.Error,
		Failed:    row.Failed,
	}
	if row.Recipients != "" {
		m.Recipients = strings.Split(row.Recipients, "\n")
	}

	for _, a := range to {
		m.To = append(m.To, domain.Address{Kind: domain.AddressKindTo, Email: a.Email, Name: a.Name})
	}

	return m, nil
}
