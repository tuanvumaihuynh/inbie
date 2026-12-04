package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/sqltype"
)

// MessageStore keeps threads, messages, their bodies, and where they live on the server.
type MessageStore struct {
	db      *DB
	queries gen.Queries
}

// NewMessageStore creates a MessageStore on db.
func NewMessageStore(db *DB, queries gen.Queries) *MessageStore {
	return &MessageStore{db: db, queries: queries}
}

// CreateThread stores thread and returns its new ID; thread.ID is ignored. It returns
// domain.ErrThreadExists when the account already has its Gmail thread ID, and
// domain.ErrAccountNotFound when the account is gone.
func (s *MessageStore) CreateThread(ctx context.Context, thread domain.Thread) (domain.ThreadID, error) {
	id, err := s.queries.ThreadCreate(ctx, s.db.writer, gen.ThreadCreateParams{
		AccountID:     int64(thread.AccountID),
		GmailThreadID: thread.GmailThreadID,
	})
	if err != nil {
		if isUniqueError(err, "threads.account_id, threads.gmail_thread_id") {
			return 0, domain.ErrThreadExists
		}

		if isForeignKeyError(err) {
			return 0, domain.ErrAccountNotFound
		}

		return 0, fmt.Errorf("create thread: %w", err)
	}

	return domain.ThreadID(id), nil
}

// GetThreadByGmailID returns the thread of the account with accountID that has Gmail's
// thread ID gmailThreadID, or domain.ErrThreadNotFound.
func (s *MessageStore) GetThreadByGmailID(ctx context.Context, accountID domain.AccountID, gmailThreadID int64) (domain.Thread, error) {
	row, err := s.queries.ThreadGetByGmailID(ctx, s.db.reader, gen.ThreadGetByGmailIDParams{
		AccountID:     int64(accountID),
		GmailThreadID: &gmailThreadID,
	})
	if err != nil {
		if isNoRowsError(err) {
			return domain.Thread{}, domain.ErrThreadNotFound
		}

		return domain.Thread{}, fmt.Errorf("get thread by gmail id: %w", err)
	}

	return threadFromRow(row), nil
}

// CreateMessage stores message with its addresses and label roles and returns its new ID,
// made from message.ReceivedAt; message.ID is ignored. It returns
// domain.ErrMessageTimeOutOfRange when no ID can hold message.ReceivedAt,
// domain.ErrMessageIDsTaken when the receive second has no free ID left,
// domain.ErrMessageExists when the account already has its Gmail message ID,
// domain.ErrAccountNotFound when the account is gone, and domain.ErrThreadNotFound when
// the account has no such thread.
func (s *MessageStore) CreateMessage(ctx context.Context, message domain.Message) (domain.MessageID, error) {
	var id domain.MessageID
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = s.nextMessageID(ctx, tx, message.ReceivedAt)
		if err != nil {
			return err
		}

		err = s.queries.MessageCreate(ctx, tx, gen.MessageCreateParams{
			Rowid:          int64(id),
			AccountID:      int64(message.AccountID),
			ThreadID:       int64(message.ThreadID),
			GmailMessageID: message.GmailMessageID,
			MessageID:      message.MessageIDHeader,
			InReplyTo:      message.InReplyTo,
			ReferenceIds:   strings.Join(message.References, " "),
			Subject:        message.Subject,
			FromText:       message.FromText(),
			ToText:         message.ToText(),
			SentAt:         (*sqltype.Time)(message.SentAt),
			ReceivedAt:     sqltype.Time(message.ReceivedAt),
			Size:           message.Size,
			Seen:           message.Flags.Seen,
			Flagged:        message.Flags.Flagged,
			HasAttachments: message.HasAttachments,
		})
		if err != nil {
			if isUniqueError(err, "messages.account_id, messages.gmail_message_id") {
				return domain.ErrMessageExists
			}

			if isForeignKeyError(err) {
				return s.missingAccountOrThread(ctx, tx, message.AccountID)
			}

			return fmt.Errorf("create message: %w", err)
		}

		positions := map[domain.AddressKind]int64{}
		for _, address := range message.Addresses {
			err := s.queries.MessageAddressCreate(ctx, tx, gen.MessageAddressCreateParams{
				MessageRowid: int64(id),
				Kind:         string(address.Kind),
				Position:     positions[address.Kind],
				Email:        strings.ToLower(address.Email),
				Name:         address.Name,
			})
			if err != nil {
				return fmt.Errorf("create message address: %w", err)
			}

			positions[address.Kind]++
		}

		if err := s.createLabelRoles(ctx, tx, id, message.LabelRoles); err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return 0, err
	}

	return id, nil
}

// missingAccountOrThread names what a message's broken foreign key points to: its
// account, or a thread of that account.
func (s *MessageStore) missingAccountOrThread(ctx context.Context, tx *sql.Tx, accountID domain.AccountID) error {
	_, err := s.queries.AccountGetByID(ctx, tx, int64(accountID))
	if err != nil {
		if isNoRowsError(err) {
			return domain.ErrAccountNotFound
		}

		return fmt.Errorf("get account by id: %w", err)
	}

	return domain.ErrThreadNotFound
}

// nextMessageID returns the ID after the last one taken in the second mail received at
// falls in. When the second's last ID is taken, it returns a free ID left by a deleted
// message, or domain.ErrMessageIDsTaken when the second has none.
func (s *MessageStore) nextMessageID(ctx context.Context, tx *sql.Tx, at time.Time) (domain.MessageID, error) {
	ids, ok := domain.MessageIDsAt(at)
	if !ok {
		return 0, domain.ErrMessageTimeOutOfRange
	}

	last, err := s.queries.MessageGetLastIDBetween(ctx, tx, gen.MessageGetLastIDBetweenParams{
		FirstID: int64(ids.First),
		LastID:  int64(ids.Last),
	})
	if err != nil {
		if isNoRowsError(err) {
			return ids.First, nil
		}

		return 0, fmt.Errorf("get last message id: %w", err)
	}

	if domain.MessageID(last) < ids.Last {
		return domain.MessageID(last) + 1, nil
	}

	free, err := s.queries.MessageGetFreeIDBetween(ctx, tx, gen.MessageGetFreeIDBetweenParams{
		FirstID: int64(ids.First),
		LastID:  int64(ids.Last),
	})
	if err != nil {
		if isNoRowsError(err) {
			return 0, domain.ErrMessageIDsTaken
		}

		return 0, fmt.Errorf("get free message id: %w", err)
	}

	return domain.MessageID(free), nil
}

// GetMessageByID returns the message with id, with its addresses and label roles, or
// domain.ErrMessageNotFound.
func (s *MessageStore) GetMessageByID(ctx context.Context, id domain.MessageID) (domain.Message, error) {
	var message domain.Message
	err := s.db.withReadTx(ctx, func(tx *sql.Tx) error {
		row, err := s.queries.MessageGetByID(ctx, tx, int64(id))
		if err != nil {
			if isNoRowsError(err) {
				return domain.ErrMessageNotFound
			}

			return fmt.Errorf("get message by id: %w", err)
		}

		addresses, err := s.queries.MessageAddressListByMessage(ctx, tx, int64(id))
		if err != nil {
			return fmt.Errorf("list message addresses: %w", err)
		}

		roles, err := s.queries.MessageLabelRoleListByMessage(ctx, tx, int64(id))
		if err != nil {
			return fmt.Errorf("list message label roles: %w", err)
		}

		message = messageFromRows(row, addresses, roles)

		return nil
	})

	return message, err
}

// UpdateMessageFlags replaces the flags of the message with id, or returns
// domain.ErrMessageNotFound.
func (s *MessageStore) UpdateMessageFlags(ctx context.Context, id domain.MessageID, flags domain.MessageFlags) error {
	n, err := s.queries.MessageUpdateFlags(ctx, s.db.writer, gen.MessageUpdateFlagsParams{
		Rowid:   int64(id),
		Seen:    flags.Seen,
		Flagged: flags.Flagged,
	})
	if err != nil {
		return fmt.Errorf("update message flags: %w", err)
	}

	if n == 0 {
		return domain.ErrMessageNotFound
	}

	return nil
}

// SetMessageLabelRoles replaces the roles Gmail's labels give the message with id, or
// returns domain.ErrMessageNotFound.
func (s *MessageStore) SetMessageLabelRoles(ctx context.Context, id domain.MessageID, roles []domain.MailboxRole) error {
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		found, err := s.queries.MessageExists(ctx, tx, int64(id))
		if err != nil {
			return fmt.Errorf("check message exists: %w", err)
		}

		if !found {
			return domain.ErrMessageNotFound
		}

		if err := s.queries.MessageLabelRoleDeleteByMessage(ctx, tx, int64(id)); err != nil {
			return fmt.Errorf("delete message label roles: %w", err)
		}

		return s.createLabelRoles(ctx, tx, id, roles)
	})
}

func (s *MessageStore) createLabelRoles(ctx context.Context, tx *sql.Tx, id domain.MessageID, roles []domain.MailboxRole) error {
	for _, role := range roles {
		err := s.queries.MessageLabelRoleCreate(ctx, tx, gen.MessageLabelRoleCreateParams{
			MessageRowid: int64(id),
			Role:         string(role),
		})
		if err != nil {
			if isForeignKeyError(err) {
				return domain.ErrMessageNotFound
			}

			return fmt.Errorf("create message label role: %w", err)
		}
	}

	return nil
}

// DeleteMessage deletes the message with id, with its body, addresses, label roles, and
// locations, or returns domain.ErrMessageNotFound.
func (s *MessageStore) DeleteMessage(ctx context.Context, id domain.MessageID) error {
	n, err := s.queries.MessageDelete(ctx, s.db.writer, int64(id))
	if err != nil {
		return fmt.Errorf("delete message: %w", err)
	}

	if n == 0 {
		return domain.ErrMessageNotFound
	}

	return nil
}

// PutMessageBody stores body, replacing the message's earlier body. It returns
// domain.ErrMessageNotFound when the message is gone.
func (s *MessageStore) PutMessageBody(ctx context.Context, body domain.MessageBody) error {
	err := s.queries.MessageBodyUpsert(ctx, s.db.writer, gen.MessageBodyUpsertParams{
		MessageRowid: int64(body.MessageID),
		Text:         body.Text,
		Quoted:       body.Quoted,
		Attachments:  strings.Join(body.Attachments, "\n"),
		Html:         body.HTML,
	})
	if err != nil {
		if isForeignKeyError(err) {
			return domain.ErrMessageNotFound
		}

		return fmt.Errorf("put message body: %w", err)
	}

	return nil
}

// GetMessageBody returns the body of the message with id. It returns
// domain.ErrMessageBodyNotFound when the body has not been fetched, and
// domain.ErrMessageNotFound when the message is gone.
func (s *MessageStore) GetMessageBody(ctx context.Context, id domain.MessageID) (domain.MessageBody, error) {
	var body domain.MessageBody
	err := s.db.withReadTx(ctx, func(tx *sql.Tx) error {
		row, err := s.queries.MessageBodyGetByMessage(ctx, tx, int64(id))
		if err != nil {
			if isNoRowsError(err) {
				return s.missingMessageOrBody(ctx, tx, id)
			}

			return fmt.Errorf("get message body: %w", err)
		}

		body = messageBodyFromRow(row)

		return nil
	})

	return body, err
}

// DeleteMessageBody deletes the body of the message with id, which stays searchable by
// its headers. It returns domain.ErrMessageBodyNotFound when there is none, and
// domain.ErrMessageNotFound when the message is gone.
func (s *MessageStore) DeleteMessageBody(ctx context.Context, id domain.MessageID) error {
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		n, err := s.queries.MessageBodyDelete(ctx, tx, int64(id))
		if err != nil {
			return fmt.Errorf("delete message body: %w", err)
		}

		if n == 0 {
			return s.missingMessageOrBody(ctx, tx, id)
		}

		return nil
	})
}

// missingMessageOrBody names what is missing when the message with id has no body: the
// message, or only its body.
func (s *MessageStore) missingMessageOrBody(ctx context.Context, tx *sql.Tx, id domain.MessageID) error {
	found, err := s.queries.MessageExists(ctx, tx, int64(id))
	if err != nil {
		return fmt.Errorf("check message exists: %w", err)
	}

	if !found {
		return domain.ErrMessageNotFound
	}

	return domain.ErrMessageBodyNotFound
}

// AddLocation records that a mailbox holds a message at a UID. It returns
// domain.ErrLocationExists when that UID already holds a message,
// domain.ErrMailboxNotFound when the mailbox is gone, and domain.ErrMessageNotFound when
// the mailbox's account has no such message.
func (s *MessageStore) AddLocation(ctx context.Context, location domain.Location) error {
	n, err := s.queries.LocationCreate(ctx, s.db.writer, gen.LocationCreateParams{
		MailboxID:    int64(location.MailboxID),
		Uid:          location.UID,
		MessageRowid: int64(location.MessageID),
	})
	if err != nil {
		if isUniqueError(err, "locations.mailbox_id, locations.uid") {
			return domain.ErrLocationExists
		}

		if isForeignKeyError(err) {
			return domain.ErrMessageNotFound
		}

		return fmt.Errorf("add location: %w", err)
	}

	if n == 0 {
		return domain.ErrMailboxNotFound
	}

	return nil
}

// GetMessageIDByLocation returns the ID of the message at uid in the mailbox with
// mailboxID, or domain.ErrLocationNotFound.
func (s *MessageStore) GetMessageIDByLocation(ctx context.Context, mailboxID domain.MailboxID, uid int64) (domain.MessageID, error) {
	id, err := s.queries.LocationGetMessageID(ctx, s.db.reader, gen.LocationGetMessageIDParams{
		MailboxID: int64(mailboxID),
		Uid:       uid,
	})
	if err != nil {
		if isNoRowsError(err) {
			return 0, domain.ErrLocationNotFound
		}

		return 0, fmt.Errorf("get message id by location: %w", err)
	}

	return domain.MessageID(id), nil
}

// DeleteLocation forgets the message at uid in the mailbox with mailboxID, or returns
// domain.ErrLocationNotFound. The message stays.
func (s *MessageStore) DeleteLocation(ctx context.Context, mailboxID domain.MailboxID, uid int64) error {
	n, err := s.queries.LocationDelete(ctx, s.db.writer, gen.LocationDeleteParams{
		MailboxID: int64(mailboxID),
		Uid:       uid,
	})
	if err != nil {
		return fmt.Errorf("delete location: %w", err)
	}

	if n == 0 {
		return domain.ErrLocationNotFound
	}

	return nil
}
