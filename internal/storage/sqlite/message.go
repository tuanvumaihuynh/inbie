package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"slices"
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
		id, err = s.createMessage(ctx, tx, message, gmailLabelIndex{})

		return err
	})
	if err != nil {
		return 0, err
	}

	return id, nil
}

func (s *MessageStore) createMessage(ctx context.Context, tx *sql.Tx, message domain.Message, labels gmailLabelIndex) (domain.MessageID, error) {
	id, err := s.nextMessageID(ctx, tx, message.ReceivedAt)
	if err != nil {
		return 0, err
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
		Answered:       message.Flags.Answered,
		HasAttachments: message.HasAttachments,
	})
	if err != nil {
		if isUniqueError(err, "messages.account_id, messages.gmail_message_id") {
			return 0, domain.ErrMessageExists
		}

		if isForeignKeyError(err) {
			return 0, s.missingAccountOrThread(ctx, tx, message.AccountID)
		}

		return 0, fmt.Errorf("create message: %w", err)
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
			return 0, fmt.Errorf("create message address: %w", err)
		}

		positions[address.Kind]++
	}

	if err := s.createLabelRoles(ctx, tx, id, message.LabelRoles); err != nil {
		return 0, err
	}

	if len(message.GmailLabels) > 0 {
		ids, err := labels.ids(ctx, s, tx, message.AccountID, message.GmailLabels)
		if err != nil {
			return 0, err
		}

		for _, labelID := range ids {
			if err := s.addGmailLabel(ctx, tx, id, labelID); err != nil {
				return 0, err
			}
		}
	}

	return id, nil
}

// gmailLabelIndex finds the mailboxes of Gmail labels by name, reading each account's
// mailboxes once per transaction.
type gmailLabelIndex map[domain.AccountID]map[string]domain.MailboxID

// ids returns the label mailboxes of the account that names name, in order; a name no
// mailbox of the account has is left out.
func (idx gmailLabelIndex) ids(ctx context.Context, s *MessageStore, tx *sql.Tx, accountID domain.AccountID, names []string) ([]domain.MailboxID, error) {
	byPath, ok := idx[accountID]
	if !ok {
		rows, err := s.queries.MailboxListByAccount(ctx, tx, int64(accountID))
		if err != nil {
			return nil, fmt.Errorf("list mailboxes: %w", err)
		}

		byPath = map[string]domain.MailboxID{}
		for _, row := range rows {
			if row.Role == nil {
				byPath[row.Path] = domain.MailboxID(row.ID)
			}
		}

		idx[accountID] = byPath
	}

	var ids []domain.MailboxID
	for _, name := range names {
		if id, ok := byPath[name]; ok && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}

	return ids, nil
}

func (s *MessageStore) addGmailLabel(ctx context.Context, tx *sql.Tx, id domain.MessageID, labelID domain.MailboxID) error {
	err := s.queries.MessageGmailLabelCreate(ctx, tx, gen.MessageGmailLabelCreateParams{
		MessageRowid: int64(id),
		MailboxID:    int64(labelID),
	})
	if err != nil {
		return fmt.Errorf("create message gmail label: %w", err)
	}

	return nil
}

func (s *MessageStore) removeGmailLabel(ctx context.Context, tx *sql.Tx, id domain.MessageID, labelID domain.MailboxID) error {
	err := s.queries.MessageGmailLabelDelete(ctx, tx, gen.MessageGmailLabelDeleteParams{
		MessageRowid: int64(id),
		MailboxID:    int64(labelID),
	})
	if err != nil {
		return fmt.Errorf("delete message gmail label: %w", err)
	}

	return nil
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
		Rowid:    int64(id),
		Seen:     flags.Seen,
		Flagged:  flags.Flagged,
		Answered: flags.Answered,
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
	for i, role := range roles {
		if slices.Contains(roles[:i], role) {
			continue
		}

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

// PutMessageBody stores body with its attachments, replacing the message's earlier
// body. It returns domain.ErrMessageNotFound when the message is gone.
func (s *MessageStore) PutMessageBody(ctx context.Context, body domain.MessageBody) error {
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		return s.putMessageBody(ctx, tx, body)
	})
}

func (s *MessageStore) putMessageBody(ctx context.Context, tx *sql.Tx, body domain.MessageBody) error {
	err := s.queries.MessageBodyUpsert(ctx, tx, gen.MessageBodyUpsertParams{
		MessageRowid: int64(body.MessageID),
		Text:         body.Text,
		Quoted:       body.Quoted,
		Attachments:  strings.Join(body.AttachmentNames(), "\n"),
		Html:         body.HTML,
	})
	if err != nil {
		if isForeignKeyError(err) {
			return domain.ErrMessageNotFound
		}

		return fmt.Errorf("put message body: %w", err)
	}

	if err := s.queries.MessageAttachmentDeleteByMessage(ctx, tx, int64(body.MessageID)); err != nil {
		return fmt.Errorf("delete message attachments: %w", err)
	}

	for i, a := range body.Attachments {
		err := s.queries.MessageAttachmentCreate(ctx, tx, gen.MessageAttachmentCreateParams{
			MessageRowid: int64(body.MessageID),
			Position:     int64(i),
			Part:         a.Part,
			Name:         a.Name,
			MimeType:     a.MIMEType,
			Size:         a.Size,
			ContentID:    a.ContentID,
			Inline:       a.Inline,
		})
		if err != nil {
			return fmt.Errorf("create message attachment: %w", err)
		}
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

		attachments, err := s.queries.MessageAttachmentListByMessage(ctx, tx, int64(id))
		if err != nil {
			return fmt.Errorf("list message attachments: %w", err)
		}

		body = messageBodyFromRow(row, attachments)

		return nil
	})

	return body, err
}

// GetAttachment returns the attachment of the message with messageID at the IMAP part
// number part. It returns domain.ErrAttachmentNotFound when the message has no such
// attachment, or its body has not been fetched.
func (s *MessageStore) GetAttachment(ctx context.Context, messageID domain.MessageID, part string) (domain.Attachment, error) {
	row, err := s.queries.MessageAttachmentGetByPart(ctx, s.db.reader, gen.MessageAttachmentGetByPartParams{
		MessageRowid: int64(messageID),
		Part:         part,
	})
	if err != nil {
		if isNoRowsError(err) {
			return domain.Attachment{}, domain.ErrAttachmentNotFound
		}

		return domain.Attachment{}, fmt.Errorf("get attachment: %w", err)
	}

	return attachmentFromRow(row), nil
}

// GetAttachmentByContentID returns the first attachment of the message with messageID
// that has the Content-ID contentID, or domain.ErrAttachmentNotFound.
func (s *MessageStore) GetAttachmentByContentID(ctx context.Context, messageID domain.MessageID, contentID string) (domain.Attachment, error) {
	row, err := s.queries.MessageAttachmentGetByContentID(ctx, s.db.reader, gen.MessageAttachmentGetByContentIDParams{
		MessageRowid: int64(messageID),
		ContentID:    &contentID,
	})
	if err != nil {
		if isNoRowsError(err) {
			return domain.Attachment{}, domain.ErrAttachmentNotFound
		}

		return domain.Attachment{}, fmt.Errorf("get attachment by content id: %w", err)
	}

	return attachmentFromRow(row), nil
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

// GetThreadByID returns the thread with id, or domain.ErrThreadNotFound.
func (s *MessageStore) GetThreadByID(ctx context.Context, id domain.ThreadID) (domain.Thread, error) {
	row, err := s.queries.ThreadGetByID(ctx, s.db.reader, int64(id))
	if err != nil {
		if isNoRowsError(err) {
			return domain.Thread{}, domain.ErrThreadNotFound
		}

		return domain.Thread{}, fmt.Errorf("get thread by id: %w", err)
	}

	return threadFromRow(row), nil
}

// SaveMailboxMessages stores messages fetched from mailbox, each at its UID, and saves
// mailbox's sync state, in one transaction, so a sync that stops carries on after the
// last batch it saved. A UID the mailbox already holds is skipped, and so is one a
// pending move takes out of it, which a local move made after the sync listed it. A
// message whose Gmail message ID the account already has gains a location, and its
// flags and label roles, instead of a second row. A new message joins the thread of its Gmail thread ID, or
// else the thread of a message it references, that has its Message-ID, or that replies
// to it; when it links several threads, they merge into the oldest. A message with the
// Message-ID of a draft the mailbox lists at its placeholder is that draft's server
// copy: the draft takes its UID. It returns the IDs of the threads that changed, and
// domain.ErrMailboxNotFound when the mailbox is gone.
func (s *MessageStore) SaveMailboxMessages(ctx context.Context, mailbox domain.Mailbox, messages []domain.LocatedMessage) ([]domain.ThreadID, error) {
	changed := threadSet{}
	labels := gmailLabelIndex{}
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		moving, err := s.queries.PendingChangeListFromUIDsByMailbox(ctx, tx, new(int64(mailbox.ID)))
		if err != nil {
			return fmt.Errorf("list pending move uids: %w", err)
		}

		for _, m := range messages {
			if slices.ContainsFunc(moving, func(uid *int64) bool { return uid != nil && *uid == m.UID }) {
				continue
			}

			if err := s.saveMailboxMessage(ctx, tx, mailbox, m, changed, labels); err != nil {
				return err
			}
		}

		n, err := s.queries.MailboxUpdate(ctx, tx, mailboxUpdateParams(mailbox))
		if err != nil {
			return fmt.Errorf("update mailbox: %w", err)
		}

		if n == 0 {
			return domain.ErrMailboxNotFound
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return changed.list(), nil
}

func (s *MessageStore) saveMailboxMessage(ctx context.Context, tx *sql.Tx, mailbox domain.Mailbox, m domain.LocatedMessage, changed threadSet, labels gmailLabelIndex) error {
	_, err := s.queries.LocationGetMessageID(ctx, tx, gen.LocationGetMessageIDParams{MailboxID: int64(mailbox.ID), Uid: m.UID})
	if err == nil {
		return nil
	}

	if !isNoRowsError(err) {
		return fmt.Errorf("get message id by location: %w", err)
	}

	message := m.Message
	message.AccountID = mailbox.AccountID

	if message.GmailMessageID != nil {
		id, err := s.queries.MessageGetIDByGmailID(ctx, tx, gen.MessageGetIDByGmailIDParams{
			AccountID:      int64(mailbox.AccountID),
			GmailMessageID: message.GmailMessageID,
		})
		if err == nil {
			threadID, _, err := s.applyState(ctx, tx, domain.MessageID(id), domain.MessageState{
				Flags:       message.Flags,
				LabelRoles:  message.LabelRoles,
				GmailLabels: message.GmailLabels,
			}, labels)
			if err != nil {
				return err
			}

			changed.add(threadID)

			return s.addLocation(ctx, tx, mailbox.ID, m.UID, domain.MessageID(id))
		}

		if !isNoRowsError(err) {
			return fmt.Errorf("get message by gmail id: %w", err)
		}
	}

	adopted, err := s.adoptDraftCopy(ctx, tx, mailbox, m, changed, labels)
	if err != nil || adopted {
		return err
	}

	message.ThreadID, err = s.resolveThread(ctx, tx, message, m.GmailThreadID, changed)
	if err != nil {
		return err
	}

	id, err := s.createMessage(ctx, tx, message, labels)
	if err != nil {
		return err
	}

	changed.add(message.ThreadID)

	return s.addLocation(ctx, tx, mailbox.ID, m.UID, id)
}

// adoptDraftCopy gives m's UID to the draft the mailbox lists at its placeholder with
// m's Message-ID, and reports whether there was one.
func (s *MessageStore) adoptDraftCopy(ctx context.Context, tx *sql.Tx, mailbox domain.Mailbox, m domain.LocatedMessage, changed threadSet, labels gmailLabelIndex) (bool, error) {
	if m.Message.MessageIDHeader == nil {
		return false, nil
	}

	row, err := s.queries.LocationGetDraftPlaceholderByMessageID(ctx, tx, gen.LocationGetDraftPlaceholderByMessageIDParams{
		MailboxID:           int64(mailbox.ID),
		DraftPlaceholderMax: domain.DraftPlaceholderMax,
		AccountID:           int64(mailbox.AccountID),
		MessageID:           m.Message.MessageIDHeader,
	})
	if err != nil {
		if isNoRowsError(err) {
			return false, nil
		}

		return false, fmt.Errorf("get draft placeholder by message id: %w", err)
	}

	id := domain.MessageID(row.MessageRowid)
	if _, err := s.queries.LocationDelete(ctx, tx, gen.LocationDeleteParams{MailboxID: int64(mailbox.ID), Uid: row.Uid}); err != nil {
		return false, fmt.Errorf("delete draft placeholder: %w", err)
	}

	if m.Message.GmailMessageID != nil {
		err := s.queries.MessageSetGmailID(ctx, tx, gen.MessageSetGmailIDParams{Rowid: int64(id), GmailMessageID: m.Message.GmailMessageID})
		if err != nil {
			return false, fmt.Errorf("set gmail message id: %w", err)
		}
	}

	threadID, _, err := s.applyState(ctx, tx, id, domain.MessageState{
		Flags:       m.Message.Flags,
		LabelRoles:  m.Message.LabelRoles,
		GmailLabels: m.Message.GmailLabels,
	}, labels)
	if err != nil {
		return false, err
	}

	changed.add(threadID)

	return true, s.addLocation(ctx, tx, mailbox.ID, m.UID, id)
}

func (s *MessageStore) addLocation(ctx context.Context, tx *sql.Tx, mailboxID domain.MailboxID, uid int64, id domain.MessageID) error {
	n, err := s.queries.LocationCreate(ctx, tx, gen.LocationCreateParams{
		MailboxID:    int64(mailboxID),
		Uid:          uid,
		MessageRowid: int64(id),
	})
	if err != nil {
		return fmt.Errorf("add location: %w", err)
	}

	if n == 0 {
		return domain.ErrMailboxNotFound
	}

	return nil
}

// resolveThread returns the thread a new message joins, creating or merging threads as
// SaveMailboxMessages describes.
func (s *MessageStore) resolveThread(ctx context.Context, tx *sql.Tx, message domain.Message, gmailThreadID *int64, changed threadSet) (domain.ThreadID, error) {
	if gmailThreadID != nil {
		row, err := s.queries.ThreadGetByGmailID(ctx, tx, gen.ThreadGetByGmailIDParams{
			AccountID:     int64(message.AccountID),
			GmailThreadID: gmailThreadID,
		})
		if err == nil {
			return domain.ThreadID(row.ID), nil
		}

		if !isNoRowsError(err) {
			return 0, fmt.Errorf("get thread by gmail id: %w", err)
		}

		return s.createThread(ctx, tx, message.AccountID, gmailThreadID)
	}

	related := append([]string{}, message.References...)
	if message.InReplyTo != nil {
		related = append(related, *message.InReplyTo)
	}

	if message.MessageIDHeader != nil {
		related = append(related, *message.MessageIDHeader)
	}

	var found []int64
	if len(related) > 0 {
		ids, err := s.queries.MessageListThreadIDsByMessageIDs(ctx, tx, gen.MessageListThreadIDsByMessageIDsParams{
			AccountID:  int64(message.AccountID),
			MessageIds: toNullStrings(related),
		})
		if err != nil {
			return 0, fmt.Errorf("list threads by message ids: %w", err)
		}

		found = append(found, ids...)
	}

	if message.MessageIDHeader != nil {
		ids, err := s.queries.MessageListThreadIDsByInReplyTo(ctx, tx, gen.MessageListThreadIDsByInReplyToParams{
			AccountID: int64(message.AccountID),
			InReplyTo: message.MessageIDHeader,
		})
		if err != nil {
			return 0, fmt.Errorf("list threads by in-reply-to: %w", err)
		}

		found = append(found, ids...)
	}

	if len(found) == 0 {
		return s.createThread(ctx, tx, message.AccountID, nil)
	}

	slices.Sort(found)
	found = slices.Compact(found)

	keep := found[0]
	for _, other := range found[1:] {
		if err := s.queries.MessageMoveToThread(ctx, tx, gen.MessageMoveToThreadParams{ToThreadID: keep, FromThreadID: other}); err != nil {
			return 0, fmt.Errorf("move messages to thread: %w", err)
		}

		if err := s.queries.ThreadDeleteEmpty(ctx, tx, []int64{other}); err != nil {
			return 0, fmt.Errorf("delete merged thread: %w", err)
		}

		changed.add(domain.ThreadID(other))
	}

	return domain.ThreadID(keep), nil
}

func (s *MessageStore) createThread(ctx context.Context, tx *sql.Tx, accountID domain.AccountID, gmailThreadID *int64) (domain.ThreadID, error) {
	id, err := s.queries.ThreadCreate(ctx, tx, gen.ThreadCreateParams{AccountID: int64(accountID), GmailThreadID: gmailThreadID})
	if err != nil {
		if isForeignKeyError(err) {
			return 0, domain.ErrAccountNotFound
		}

		return 0, fmt.Errorf("create thread: %w", err)
	}

	return domain.ThreadID(id), nil
}

func toNullStrings(values []string) []*string {
	out := make([]*string, len(values))
	for i := range values {
		out[i] = &values[i]
	}

	return out
}

// UpdateMessageStates applies the flags, label roles and Gmail labels of the messages
// at the UIDs of the mailbox with mailboxID, writing only what differs. A UID the
// mailbox does not hold is skipped. It returns the IDs of the threads that changed.
func (s *MessageStore) UpdateMessageStates(ctx context.Context, mailboxID domain.MailboxID, states []domain.MessageState) ([]domain.ThreadID, error) {
	changed := threadSet{}
	labels := gmailLabelIndex{}
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		for _, state := range states {
			id, err := s.queries.LocationGetMessageID(ctx, tx, gen.LocationGetMessageIDParams{MailboxID: int64(mailboxID), Uid: state.UID})
			if err != nil {
				if isNoRowsError(err) {
					continue
				}

				return fmt.Errorf("get message id by location: %w", err)
			}

			threadID, updated, err := s.applyState(ctx, tx, domain.MessageID(id), state, labels)
			if err != nil {
				return err
			}

			if updated {
				changed.add(threadID)
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return changed.list(), nil
}

// applyState writes the flags, label roles and Gmail labels of state to the message with
// id where they differ, and returns the message's thread and whether anything changed.
// Gmail labels are left as they are when state has none. A flag, the inbox role or a
// label with a pending change keeps its local value, so a server that has not taken a
// click yet does not undo it.
func (s *MessageStore) applyState(ctx context.Context, tx *sql.Tx, id domain.MessageID, state domain.MessageState, labels gmailLabelIndex) (domain.ThreadID, bool, error) {
	row, err := s.queries.MessageGetState(ctx, tx, int64(id))
	if err != nil {
		if isNoRowsError(err) {
			return 0, false, domain.ErrMessageNotFound
		}

		return 0, false, fmt.Errorf("get message state: %w", err)
	}

	kinds, err := s.queries.PendingChangeListKindsByMessage(ctx, tx, int64(id))
	if err != nil {
		return 0, false, fmt.Errorf("list pending change kinds: %w", err)
	}

	roles, err := s.queries.MessageLabelRoleListByMessage(ctx, tx, int64(id))
	if err != nil {
		return 0, false, fmt.Errorf("list message label roles: %w", err)
	}

	for _, kind := range kinds {
		switch domain.ChangeKind(kind) {
		case domain.ChangeKindSeen:
			state.Flags.Seen = row.Seen
		case domain.ChangeKindFlagged:
			state.Flags.Flagged = row.Flagged
		case domain.ChangeKindAnswered:
			state.Flags.Answered = row.Answered
		case domain.ChangeKindInbox:
			state.LabelRoles = slices.DeleteFunc(slices.Clone(state.LabelRoles), func(r domain.MailboxRole) bool { return r == domain.MailboxRoleInbox })
			if slices.Contains(roles, string(domain.MailboxRoleInbox)) {
				state.LabelRoles = append(state.LabelRoles, domain.MailboxRoleInbox)
			}
		}
	}

	updated := false
	if row.Seen != state.Flags.Seen || row.Flagged != state.Flags.Flagged || row.Answered != state.Flags.Answered {
		_, err := s.queries.MessageUpdateFlags(ctx, tx, gen.MessageUpdateFlagsParams{
			Rowid:    int64(id),
			Seen:     state.Flags.Seen,
			Flagged:  state.Flags.Flagged,
			Answered: state.Flags.Answered,
		})
		if err != nil {
			return 0, false, fmt.Errorf("update message flags: %w", err)
		}

		updated = true
	}

	if !sameRoles(roles, state.LabelRoles) {
		if err := s.queries.MessageLabelRoleDeleteByMessage(ctx, tx, int64(id)); err != nil {
			return 0, false, fmt.Errorf("delete message label roles: %w", err)
		}

		if err := s.createLabelRoles(ctx, tx, id, state.LabelRoles); err != nil {
			return 0, false, err
		}

		updated = true
	}

	if state.GmailLabels != nil {
		changed, err := s.applyGmailLabels(ctx, tx, id, domain.AccountID(row.AccountID), state.GmailLabels, labels)
		if err != nil {
			return 0, false, err
		}

		updated = updated || changed
	}

	return domain.ThreadID(row.ThreadID), updated, nil
}

// applyGmailLabels gives the message with id the labels names, except that a label
// with a pending change stays as it is locally. It reports whether a label changed.
func (s *MessageStore) applyGmailLabels(ctx context.Context, tx *sql.Tx, id domain.MessageID, accountID domain.AccountID, names []string, labels gmailLabelIndex) (bool, error) {
	want, err := labels.ids(ctx, s, tx, accountID, names)
	if err != nil {
		return false, err
	}

	current, err := s.queries.MessageGmailLabelListByMessage(ctx, tx, int64(id))
	if err != nil {
		return false, fmt.Errorf("list message gmail labels: %w", err)
	}

	pending, err := s.queries.PendingChangeListLabelsByMessage(ctx, tx, int64(id))
	if err != nil {
		return false, fmt.Errorf("list pending label changes: %w", err)
	}

	kept := func(labelID int64) bool {
		return slices.ContainsFunc(pending, func(p *int64) bool { return p != nil && *p == labelID })
	}

	changed := false
	for _, labelID := range current {
		if kept(labelID) || slices.Contains(want, domain.MailboxID(labelID)) {
			continue
		}

		if err := s.removeGmailLabel(ctx, tx, id, domain.MailboxID(labelID)); err != nil {
			return false, err
		}

		changed = true
	}

	for _, labelID := range want {
		if kept(int64(labelID)) || slices.Contains(current, int64(labelID)) {
			continue
		}

		if err := s.addGmailLabel(ctx, tx, id, labelID); err != nil {
			return false, err
		}

		changed = true
	}

	return changed, nil
}

func sameRoles(stored []string, roles []domain.MailboxRole) bool {
	want := make([]string, len(roles))
	for i, role := range roles {
		want[i] = string(role)
	}

	slices.Sort(want)
	want = slices.Compact(want)

	return slices.Equal(stored, want)
}

// ListLocationUIDs returns the UIDs the mailbox with mailboxID holds, in ascending
// order.
func (s *MessageStore) ListLocationUIDs(ctx context.Context, mailboxID domain.MailboxID) ([]int64, error) {
	uids, err := s.queries.LocationListUIDsByMailbox(ctx, s.db.reader, int64(mailboxID))
	if err != nil {
		return nil, fmt.Errorf("list location uids: %w", err)
	}

	return uids, nil
}

// CountLocations returns how many messages the mailbox with mailboxID holds.
func (s *MessageStore) CountLocations(ctx context.Context, mailboxID domain.MailboxID) (int64, error) {
	n, err := s.queries.LocationCountByMailbox(ctx, s.db.reader, int64(mailboxID))
	if err != nil {
		return 0, fmt.Errorf("count locations: %w", err)
	}

	return n, nil
}

// DeleteLocations forgets the messages at uids in the mailbox with mailboxID and
// returns the IDs of their threads. A UID the mailbox does not hold is skipped. The
// messages stay; DeleteMessagesWithoutLocation removes those left nowhere.
func (s *MessageStore) DeleteLocations(ctx context.Context, mailboxID domain.MailboxID, uids []int64) ([]domain.ThreadID, error) {
	changed := threadSet{}
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		for _, uid := range uids {
			params := gen.LocationGetMessageIDParams{MailboxID: int64(mailboxID), Uid: uid}
			id, err := s.queries.LocationGetMessageID(ctx, tx, params)
			if err != nil {
				if isNoRowsError(err) {
					continue
				}

				return fmt.Errorf("get message id by location: %w", err)
			}

			row, err := s.queries.MessageGetState(ctx, tx, id)
			if err != nil {
				return fmt.Errorf("get message state: %w", err)
			}

			_, err = s.queries.LocationDelete(ctx, tx, gen.LocationDeleteParams{MailboxID: int64(mailboxID), Uid: uid})
			if err != nil {
				return fmt.Errorf("delete location: %w", err)
			}

			changed.add(domain.ThreadID(row.ThreadID))
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return changed.list(), nil
}

// threadDeleteBatch is how many thread IDs one statement checks, well under SQLite's
// limit on bound parameters.
const threadDeleteBatch = 500

// DeleteMessagesWithoutLocation deletes the messages of the account with accountID that
// no mailbox holds any more, and the threads left empty. A draft whose latest version
// waits for the server stays. It returns the messages it deleted and the threads that
// lost them.
func (s *MessageStore) DeleteMessagesWithoutLocation(ctx context.Context, accountID domain.AccountID) (domain.DeletedMessages, error) {
	var deleted domain.DeletedMessages
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		rows, err := s.queries.MessageDeleteWithoutLocation(ctx, tx, int64(accountID))
		if err != nil {
			return fmt.Errorf("delete messages without location: %w", err)
		}

		threads := make([]int64, 0, len(rows))
		for _, row := range rows {
			deleted.Messages = append(deleted.Messages, domain.MessageID(row.Rowid))
			threads = append(threads, row.ThreadID)
		}

		slices.Sort(threads)
		threads = slices.Compact(threads)
		for batch := range slices.Chunk(threads, threadDeleteBatch) {
			if err := s.queries.ThreadDeleteEmpty(ctx, tx, batch); err != nil {
				return fmt.Errorf("delete empty threads: %w", err)
			}
		}

		for _, id := range threads {
			deleted.Threads = append(deleted.Threads, domain.ThreadID(id))
		}

		return nil
	})
	if err != nil {
		return domain.DeletedMessages{}, err
	}

	slices.Sort(deleted.Messages)

	return deleted, nil
}

// ListMessagesWithoutBody returns where to fetch the bodies of the messages filter
// selects: one location per message, newest first.
func (s *MessageStore) ListMessagesWithoutBody(ctx context.Context, filter domain.MissingBodyFilter) ([]domain.Location, error) {
	before := int64(math.MaxInt64)
	if filter.Before != nil {
		before = int64(*filter.Before)
	}

	rows, err := s.queries.MessageListWithoutBody(ctx, s.db.reader, gen.MessageListWithoutBodyParams{
		AccountID: int64(filter.AccountID),
		BeforeID:  before,
		Limit:     int64(filter.Limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list messages without body: %w", err)
	}

	locations := make([]domain.Location, 0, len(rows))
	for _, row := range rows {
		locations = appendLocation(locations, domain.Location{
			MailboxID: domain.MailboxID(row.MailboxID),
			UID:       row.Uid,
			MessageID: domain.MessageID(row.Rowid),
		})
	}

	return locations, nil
}

// CountMessagesWithoutBody returns how many messages of the account with accountID have
// no body yet.
func (s *MessageStore) CountMessagesWithoutBody(ctx context.Context, accountID domain.AccountID) (int64, error) {
	n, err := s.queries.MessageCountWithoutBody(ctx, s.db.reader, int64(accountID))
	if err != nil {
		return 0, fmt.Errorf("count messages without body: %w", err)
	}

	return n, nil
}

// ListThreadMessagesWithoutBody returns where to fetch the bodies of the messages of
// the thread with threadID that have none: one location per message, newest first.
func (s *MessageStore) ListThreadMessagesWithoutBody(ctx context.Context, threadID domain.ThreadID) ([]domain.Location, error) {
	rows, err := s.queries.MessageListWithoutBodyByThread(ctx, s.db.reader, int64(threadID))
	if err != nil {
		return nil, fmt.Errorf("list thread messages without body: %w", err)
	}

	locations := make([]domain.Location, 0, len(rows))
	for _, row := range rows {
		locations = appendLocation(locations, domain.Location{
			MailboxID: domain.MailboxID(row.MailboxID),
			UID:       row.Uid,
			MessageID: domain.MessageID(row.Rowid),
		})
	}

	return locations, nil
}

// appendLocation adds location unless the last one is of the same message, which a
// message in two mailboxes gives.
func appendLocation(locations []domain.Location, location domain.Location) []domain.Location {
	if n := len(locations); n > 0 && locations[n-1].MessageID == location.MessageID {
		return locations
	}

	return append(locations, location)
}

// GetMessageBodiesSize returns how many bytes the stored bodies take, text, quoted
// text, attachment names and HTML together.
func (s *MessageStore) GetMessageBodiesSize(ctx context.Context) (int64, error) {
	var size int64
	err := s.db.reader.QueryRowContext(ctx, `SELECT coalesce(sum(octet_length(text) + octet_length(quoted) + octet_length(attachments) + coalesce(octet_length(html), 0)), 0) FROM message_bodies`).Scan(&size)
	if err != nil {
		return 0, fmt.Errorf("get message bodies size: %w", err)
	}

	return size, nil
}

// threadSet collects the IDs of the threads a write changed.
type threadSet map[domain.ThreadID]struct{}

func (t threadSet) add(id domain.ThreadID) {
	t[id] = struct{}{}
}

func (t threadSet) list() []domain.ThreadID {
	ids := make([]domain.ThreadID, 0, len(t))
	for id := range t {
		ids = append(ids, id)
	}

	slices.Sort(ids)

	return ids
}

// snippetChars is how much of a body ListThreadSummaries reads for a snippet, before
// its white space is folded.
const snippetChars = 400

// ListThreadSummaries returns a summary of the thread of each message with ids, in the
// order of ids. A summary counts the thread's messages in trash's scope; a message that
// is gone is left out.
func (s *MessageStore) ListThreadSummaries(ctx context.Context, ids []domain.MessageID, trash domain.TrashScope) ([]domain.ThreadSummary, error) {
	if len(ids) == 0 {
		return []domain.ThreadSummary{}, nil
	}

	var summaries []domain.ThreadSummary
	err := s.db.withReadTx(ctx, func(tx *sql.Tx) error {
		rows, err := s.queries.MessageListByIDsWithSnippet(ctx, tx, gen.MessageListByIDsWithSnippetParams{
			SnippetChars: snippetChars,
			Ids:          int64s(ids),
		})
		if err != nil {
			return fmt.Errorf("list messages by ids: %w", err)
		}

		byID := make(map[domain.MessageID]gen.MessageListByIDsWithSnippetRow, len(rows))
		threadIDs := make([]int64, 0, len(rows))
		for _, row := range rows {
			byID[domain.MessageID(row.Rowid)] = row
			threadIDs = append(threadIDs, row.ThreadID)
		}

		states, err := s.queries.MessageListStatesByThreads(ctx, tx, threadIDs)
		if err != nil {
			return fmt.Errorf("list message states by threads: %w", err)
		}

		byThread := map[domain.ThreadID][]gen.MessageListStatesByThreadsRow{}
		for _, state := range states {
			if trash.Includes(state.Trashed != 0, state.Junk != 0) {
				byThread[domain.ThreadID(state.ThreadID)] = append(byThread[domain.ThreadID(state.ThreadID)], state)
			}
		}

		summaries = make([]domain.ThreadSummary, 0, len(ids))
		for _, id := range ids {
			row, ok := byID[id]
			if !ok {
				continue
			}

			summaries = append(summaries, threadSummaryFromRows(row, byThread[domain.ThreadID(row.ThreadID)]))
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return summaries, nil
}

// ListThreadMessages returns the messages of the thread with id, oldest first, each
// with its addresses, its body when it is stored, and whether its remote content may
// load. It returns domain.ErrThreadNotFound when the thread is gone.
func (s *MessageStore) ListThreadMessages(ctx context.Context, id domain.ThreadID) ([]domain.ThreadMessage, error) {
	var messages []domain.ThreadMessage
	err := s.db.withReadTx(ctx, func(tx *sql.Tx) error {
		if _, err := s.queries.ThreadGetByID(ctx, tx, int64(id)); err != nil {
			if isNoRowsError(err) {
				return domain.ErrThreadNotFound
			}

			return fmt.Errorf("get thread by id: %w", err)
		}

		rows, err := s.queries.MessageListByThread(ctx, tx, int64(id))
		if err != nil {
			return fmt.Errorf("list messages by thread: %w", err)
		}

		addresses, err := s.queries.MessageAddressListByThread(ctx, tx, int64(id))
		if err != nil {
			return fmt.Errorf("list message addresses by thread: %w", err)
		}

		bodies, err := s.queries.MessageBodyListByThread(ctx, tx, int64(id))
		if err != nil {
			return fmt.Errorf("list message bodies by thread: %w", err)
		}

		attachments, err := s.queries.MessageAttachmentListByThread(ctx, tx, int64(id))
		if err != nil {
			return fmt.Errorf("list message attachments by thread: %w", err)
		}

		roles, err := s.queries.MessageRoleListByThread(ctx, tx, int64(id))
		if err != nil {
			return fmt.Errorf("list message roles by thread: %w", err)
		}

		messages = threadMessagesFromRows(rows, addresses, bodies, attachments, roles)

		return setRemoteContent(ctx, s.queries, tx, id, messages)
	})
	if err != nil {
		return nil, err
	}

	return messages, nil
}

// contactScanLimit is how many address rows ListContactsByPrefix ranks at most, so a
// short prefix stays fast.
const contactScanLimit = 5000

// ListContactsByPrefix returns up to limit addresses that start with prefix, the most
// used first, each with the latest name it was written with.
func (s *MessageStore) ListContactsByPrefix(ctx context.Context, prefix string, limit int) ([]domain.Contact, error) {
	prefix = strings.ToLower(prefix)
	if prefix == "" {
		return []domain.Contact{}, nil
	}

	var contacts []domain.Contact
	err := s.db.withReadTx(ctx, func(tx *sql.Tx) error {
		rows, err := s.queries.MessageAddressListEmailsByPrefix(ctx, tx, gen.MessageAddressListEmailsByPrefixParams{
			Prefix:    prefix,
			PrefixEnd: prefixEnd(prefix),
			ScanLimit: contactScanLimit,
			Limit:     int64(limit),
		})
		if err != nil {
			return fmt.Errorf("list emails by prefix: %w", err)
		}

		contacts = make([]domain.Contact, 0, len(rows))
		for _, row := range rows {
			name, err := s.queries.MessageAddressGetLatestName(ctx, tx, row.Email)
			if err != nil && !isNoRowsError(err) {
				return fmt.Errorf("get latest name: %w", err)
			}

			contacts = append(contacts, domain.Contact{Email: row.Email, Name: name})
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return contacts, nil
}

// prefixEnd returns the smallest string after every string that starts with prefix.
// prefix is valid UTF-8, so its last byte is below 0xff.
func prefixEnd(prefix string) string {
	b := []byte(prefix)
	b[len(b)-1]++

	return string(b)
}

// ListLocationsWithoutBodyByUIDs returns where the messages at uids in the mailbox with
// mailboxID live, for those that have no body yet, newest first. A UID the mailbox does
// not hold is left out.
func (s *MessageStore) ListLocationsWithoutBodyByUIDs(ctx context.Context, mailboxID domain.MailboxID, uids []int64) ([]domain.Location, error) {
	if len(uids) == 0 {
		return []domain.Location{}, nil
	}

	rows, err := s.queries.LocationListWithoutBodyByUIDs(ctx, s.db.reader, gen.LocationListWithoutBodyByUIDsParams{
		MailboxID: int64(mailboxID),
		Uids:      uids,
	})
	if err != nil {
		return nil, fmt.Errorf("list locations without body by uids: %w", err)
	}

	locations := make([]domain.Location, 0, len(rows))
	for _, row := range rows {
		locations = append(locations, domain.Location{
			MailboxID: mailboxID,
			UID:       row.Uid,
			MessageID: domain.MessageID(row.MessageRowid),
		})
	}

	return locations, nil
}

// ListThreadIDsByUIDs returns the thread of each of uids the mailbox holds, by UID.
func (s *MessageStore) ListThreadIDsByUIDs(ctx context.Context, mailboxID domain.MailboxID, uids []int64) (map[int64]domain.ThreadID, error) {
	threads := make(map[int64]domain.ThreadID, len(uids))
	if len(uids) == 0 {
		return threads, nil
	}

	rows, err := s.queries.LocationListThreadIDsByUIDs(ctx, s.db.reader, gen.LocationListThreadIDsByUIDsParams{
		MailboxID: int64(mailboxID),
		Uids:      uids,
	})
	if err != nil {
		return nil, fmt.Errorf("list thread ids by uids: %w", err)
	}

	for _, row := range rows {
		threads[row.Uid] = domain.ThreadID(row.ThreadID)
	}

	return threads, nil
}

// ListThreadIDsByMessageIDs returns the threads of the messages with ids, each once.
func (s *MessageStore) ListThreadIDsByMessageIDs(ctx context.Context, ids []domain.MessageID) ([]domain.ThreadID, error) {
	if len(ids) == 0 {
		return []domain.ThreadID{}, nil
	}

	rows, err := s.queries.MessageListThreadIDsByIDs(ctx, s.db.reader, int64s(ids))
	if err != nil {
		return nil, fmt.Errorf("list thread ids by message ids: %w", err)
	}

	threads := make([]domain.ThreadID, len(rows))
	for i, id := range rows {
		threads[i] = domain.ThreadID(id)
	}

	return threads, nil
}

func int64s[T ~int64](values []T) []int64 {
	out := make([]int64, len(values))
	for i, v := range values {
		out[i] = int64(v)
	}

	return out
}

// ListReceivedAddresses returns up to limit addresses mail was received at, the one with
// the most mail first. Sent mail has no receiving address of its own, so it is left out.
func (s *MessageStore) ListReceivedAddresses(ctx context.Context, limit int) ([]domain.ReceivedAddress, error) {
	rows, err := s.queries.MessageAddressListDeliveredTo(ctx, s.db.reader, int64(limit))
	if err != nil {
		return nil, fmt.Errorf("list delivered-to addresses: %w", err)
	}

	addresses := make([]domain.ReceivedAddress, len(rows))
	for i, row := range rows {
		addresses[i] = domain.ReceivedAddress{
			Email:          row.Email,
			MessageCount:   int(row.MessageCount),
			LastReceivedAt: time.Time(row.ReceivedAt),
		}
	}

	return addresses, nil
}

// GetLatestReceivingAccountID returns the account that most recently received mail at
// email, outside sent mail. It returns domain.ErrNoMailReceivedAt when none did.
func (s *MessageStore) GetLatestReceivingAccountID(ctx context.Context, email string) (domain.AccountID, error) {
	id, err := s.queries.MessageAddressGetLatestDeliveredToAccount(ctx, s.db.reader, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		if isNoRowsError(err) {
			return 0, domain.ErrNoMailReceivedAt
		}

		return 0, fmt.Errorf("get latest delivered-to account: %w", err)
	}

	return domain.AccountID(id), nil
}
