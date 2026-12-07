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

// SaveDraft keeps a version of a draft in one transaction: its message, listed in
// version.MailboxID at the draft's placeholder UID, its body, and the raw message that
// waits for the server. A new draft joins the thread of the mail it answers. A version
// that replaces one the server holds queues that one's removal; one that replaces a
// version still waiting replaces it before it leaves. It returns
// domain.ErrDraftNotFound when version.ID is not a draft of the account.
func (s *MessageStore) SaveDraft(ctx context.Context, version domain.DraftVersion) (domain.SavedDraft, error) {
	changed := threadSet{}
	var draft domain.Draft
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		message := version.Message
		var err error
		if version.ID == nil {
			message.ThreadID, err = s.resolveThread(ctx, tx, message, nil, changed)
			if err != nil {
				return err
			}

			message.ID, err = s.createMessage(ctx, tx, message, gmailLabelIndex{})
			if err != nil {
				return err
			}
		} else {
			message.ID = *version.ID
			message.ThreadID, err = s.replaceDraftMessage(ctx, tx, message)
			if err != nil {
				return err
			}
		}

		changed.add(message.ThreadID)
		draft = domain.Draft{ID: message.ID, AccountID: message.AccountID, Kind: version.Kind, Answers: version.Answers}

		body := version.Body
		body.MessageID = message.ID
		if err := s.putMessageBody(ctx, tx, body); err != nil {
			return err
		}

		number, err := s.queries.DraftUpsert(ctx, tx, gen.DraftUpsertParams{
			MessageRowid:        int64(message.ID),
			AccountID:           int64(message.AccountID),
			Kind:                string(version.Kind),
			AnswersMessageRowid: (*int64)(version.Answers),
			Raw:                 version.Raw,
			SavedAt:             sqltype.Time(version.SavedAt),
		})
		if err != nil {
			return fmt.Errorf("upsert draft: %w", err)
		}

		return s.ensureDraftPlaceholder(ctx, tx, version.MailboxID, number, message.ID)
	})
	if err != nil {
		return domain.SavedDraft{}, err
	}

	return domain.SavedDraft{Draft: draft, Threads: changed.list()}, nil
}

// ensureDraftPlaceholder lists the draft with the local number in the mailbox with
// mailboxID at its placeholder UID, unless it is listed there already.
func (s *MessageStore) ensureDraftPlaceholder(ctx context.Context, tx *sql.Tx, mailboxID domain.MailboxID, number int64, id domain.MessageID) error {
	uid := domain.DraftPlaceholderUID(number)
	_, err := s.queries.LocationGetMessageID(ctx, tx, gen.LocationGetMessageIDParams{MailboxID: int64(mailboxID), Uid: uid})
	if err == nil {
		return nil
	}

	if !isNoRowsError(err) {
		return fmt.Errorf("get message id by location: %w", err)
	}

	return s.addLocation(ctx, tx, mailboxID, uid, id)
}

// replaceDraftMessage writes message over the draft with message.ID and returns its
// thread. When the server holds the version it replaces, that version's removal is
// queued.
func (s *MessageStore) replaceDraftMessage(ctx context.Context, tx *sql.Tx, message domain.Message) (domain.ThreadID, error) {
	row, err := s.getDraftMessage(ctx, tx, message.ID)
	if err != nil {
		return 0, err
	}

	if domain.AccountID(row.AccountID) != message.AccountID {
		return 0, domain.ErrDraftNotFound
	}

	if err := s.queueDraftRemoval(ctx, tx, row); err != nil {
		return 0, err
	}

	_, err = s.queries.MessageUpdateDraft(ctx, tx, gen.MessageUpdateDraftParams{
		Rowid:          int64(message.ID),
		MessageID:      message.MessageIDHeader,
		InReplyTo:      message.InReplyTo,
		ReferenceIds:   strings.Join(message.References, " "),
		Subject:        message.Subject,
		FromText:       message.FromText(),
		ToText:         message.ToText(),
		SentAt:         (*sqltype.Time)(message.SentAt),
		ReceivedAt:     sqltype.Time(message.ReceivedAt),
		Size:           message.Size,
		HasAttachments: message.HasAttachments,
	})
	if err != nil {
		return 0, fmt.Errorf("update draft message: %w", err)
	}

	if err := s.queries.MessageAddressDeleteByMessage(ctx, tx, int64(message.ID)); err != nil {
		return 0, fmt.Errorf("delete message addresses: %w", err)
	}

	positions := map[domain.AddressKind]int64{}
	for _, address := range message.Addresses {
		err := s.queries.MessageAddressCreate(ctx, tx, gen.MessageAddressCreateParams{
			MessageRowid: int64(message.ID),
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

	if err := s.queries.MessageLabelRoleDeleteByMessage(ctx, tx, int64(message.ID)); err != nil {
		return 0, fmt.Errorf("delete message label roles: %w", err)
	}

	if err := s.createLabelRoles(ctx, tx, message.ID, message.LabelRoles); err != nil {
		return 0, err
	}

	return domain.ThreadID(row.ThreadID), nil
}

// getDraftMessage returns the message of the draft with id, or domain.ErrDraftNotFound
// when it is gone or not a draft.
func (s *MessageStore) getDraftMessage(ctx context.Context, tx *sql.Tx, id domain.MessageID) (gen.Message, error) {
	isDraft, err := s.queries.MessageIsDraft(ctx, tx, int64(id))
	if err != nil {
		return gen.Message{}, fmt.Errorf("check message is draft: %w", err)
	}

	if isDraft == nil || !*isDraft {
		return gen.Message{}, domain.ErrDraftNotFound
	}

	row, err := s.queries.MessageGetByID(ctx, tx, int64(id))
	if err != nil {
		if isNoRowsError(err) {
			return gen.Message{}, domain.ErrDraftNotFound
		}

		return gen.Message{}, fmt.Errorf("get message by id: %w", err)
	}

	return row, nil
}

// queueDraftRemoval queues the removal of the draft version row holds when the server
// has it: a version still waiting to leave never reached it. A version with no
// Message-ID cannot be found there and stays.
func (s *MessageStore) queueDraftRemoval(ctx context.Context, tx *sql.Tx, row gen.Message) error {
	pending, err := s.queries.DraftCountPending(ctx, tx, row.Rowid)
	if err != nil {
		return fmt.Errorf("count pending draft: %w", err)
	}

	if pending > 0 || row.MessageID == nil {
		return nil
	}

	err = s.queries.DraftRemovalCreate(ctx, tx, gen.DraftRemovalCreateParams{AccountID: row.AccountID, MessageID: *row.MessageID})
	if err != nil {
		return fmt.Errorf("create draft removal: %w", err)
	}

	return nil
}

// GetDraft returns the draft with id. A draft another app wrote is a new message. It
// returns domain.ErrDraftNotFound when the message is gone or not a draft.
func (s *MessageStore) GetDraft(ctx context.Context, id domain.MessageID) (domain.Draft, error) {
	var draft domain.Draft
	err := s.db.withReadTx(ctx, func(tx *sql.Tx) error {
		row, err := s.queries.DraftGetByMessage(ctx, tx, int64(id))
		if err == nil {
			draft = domain.Draft{
				ID:        id,
				AccountID: domain.AccountID(row.AccountID),
				Kind:      domain.DraftKind(row.Kind),
				Answers:   (*domain.MessageID)(row.AnswersMessageRowid),
			}

			return nil
		}

		if !isNoRowsError(err) {
			return fmt.Errorf("get draft: %w", err)
		}

		message, err := s.getDraftMessage(ctx, tx, id)
		if err != nil {
			return err
		}

		draft = domain.Draft{ID: id, AccountID: domain.AccountID(message.AccountID), Kind: domain.DraftKindNew}

		return nil
	})

	return draft, err
}

// DeleteDraft deletes the draft with id and queues its removal from the server, and
// returns the thread and the account that changed. It returns domain.ErrDraftNotFound
// when the message is gone or not a draft.
func (s *MessageStore) DeleteDraft(ctx context.Context, id domain.MessageID) (domain.LocalChange, error) {
	var change domain.LocalChange
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		row, err := s.getDraftMessage(ctx, tx, id)
		if err != nil {
			return err
		}

		if err := s.queueDraftRemoval(ctx, tx, row); err != nil {
			return err
		}

		if _, err := s.queries.MessageDelete(ctx, tx, int64(id)); err != nil {
			return fmt.Errorf("delete message: %w", err)
		}

		if err := s.queries.ThreadDeleteEmpty(ctx, tx, []int64{row.ThreadID}); err != nil {
			return fmt.Errorf("delete empty thread: %w", err)
		}

		change = domain.LocalChange{
			Threads:  []domain.ThreadID{domain.ThreadID(row.ThreadID)},
			Accounts: []domain.AccountID{domain.AccountID(row.AccountID)},
		}

		return nil
	})

	return change, err
}

// ListDraftUploads returns the drafts of the account with accountID whose latest
// version waits for the server and was saved before savedBefore, oldest save first.
func (s *MessageStore) ListDraftUploads(ctx context.Context, accountID domain.AccountID, savedBefore time.Time) ([]domain.DraftUpload, error) {
	rows, err := s.queries.DraftListUploads(ctx, s.db.reader, gen.DraftListUploadsParams{
		AccountID:   int64(accountID),
		SavedBefore: sqltype.Time(savedBefore),
	})
	if err != nil {
		return nil, fmt.Errorf("list draft uploads: %w", err)
	}

	uploads := make([]domain.DraftUpload, 0, len(rows))
	for _, row := range rows {
		upload := domain.DraftUpload{
			MessageID: domain.MessageID(row.MessageRowid),
			AccountID: accountID,
			Version:   row.Version,
			Raw:       row.Raw,
		}
		if row.MessageID != nil {
			upload.MessageIDHeader = *row.MessageID
		}

		uploads = append(uploads, upload)
	}

	return uploads, nil
}

// CompleteDraftUpload records that the server took a version of a draft and returns the
// threads that changed. The draft's placeholders give way to the location the server
// gave the version, and the message takes its Gmail message ID. A version not located
// keeps its placeholder in uploaded.MailboxID until SaveMailboxMessages finds the copy.
// A version that is no longer the latest, or whose draft was deleted meanwhile, is
// queued for removal.
func (s *MessageStore) CompleteDraftUpload(ctx context.Context, uploaded domain.DraftUploaded) ([]domain.ThreadID, error) {
	upload := uploaded.Upload
	var threads []domain.ThreadID
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		number, err := s.queries.DraftMarkUploaded(ctx, tx, gen.DraftMarkUploadedParams{
			MessageRowid: int64(upload.MessageID),
			Version:      upload.Version,
		})
		if err != nil {
			if !isNoRowsError(err) {
				return fmt.Errorf("mark draft uploaded: %w", err)
			}

			err := s.queries.DraftRemovalCreate(ctx, tx, gen.DraftRemovalCreateParams{
				AccountID: int64(upload.AccountID),
				MessageID: upload.MessageIDHeader,
			})
			if err != nil {
				return fmt.Errorf("create draft removal: %w", err)
			}

			return nil
		}

		if l := uploaded.Location; l != nil {
			err := s.queries.LocationDeleteDraftPlaceholders(ctx, tx, gen.LocationDeleteDraftPlaceholdersParams{
				MessageRowid:        int64(upload.MessageID),
				DraftPlaceholderMax: domain.DraftPlaceholderMax,
			})
			if err != nil {
				return fmt.Errorf("delete draft placeholders: %w", err)
			}

			_, err = s.queries.LocationCreate(ctx, tx, gen.LocationCreateParams{
				MailboxID:    int64(l.MailboxID),
				Uid:          l.UID,
				MessageRowid: int64(upload.MessageID),
			})
			if err != nil && !isUniqueError(err, "locations.mailbox_id, locations.uid") {
				return fmt.Errorf("add location: %w", err)
			}
		} else if err := s.ensureDraftPlaceholder(ctx, tx, uploaded.MailboxID, number, upload.MessageID); err != nil {
			return err
		}

		if uploaded.GmailMessageID != nil {
			err := s.queries.MessageSetGmailID(ctx, tx, gen.MessageSetGmailIDParams{
				Rowid:          int64(upload.MessageID),
				GmailMessageID: uploaded.GmailMessageID,
			})
			if err != nil && !isUniqueError(err, "messages.account_id, messages.gmail_message_id") {
				return fmt.Errorf("set gmail message id: %w", err)
			}
		}

		row, err := s.queries.MessageGetAccountAndThread(ctx, tx, int64(upload.MessageID))
		if err != nil {
			return fmt.Errorf("get message account and thread: %w", err)
		}

		threads = []domain.ThreadID{domain.ThreadID(row.ThreadID)}

		return nil
	})

	return threads, err
}

// ListDraftRemovals returns the draft versions of the account with accountID to delete
// from the server, oldest first.
func (s *MessageStore) ListDraftRemovals(ctx context.Context, accountID domain.AccountID) ([]domain.DraftRemoval, error) {
	rows, err := s.queries.DraftRemovalListByAccount(ctx, s.db.reader, int64(accountID))
	if err != nil {
		return nil, fmt.Errorf("list draft removals: %w", err)
	}

	removals := make([]domain.DraftRemoval, len(rows))
	for i, row := range rows {
		removals[i] = domain.DraftRemoval{
			ID:              row.ID,
			AccountID:       domain.AccountID(row.AccountID),
			MessageIDHeader: row.MessageID,
		}
	}

	return removals, nil
}

// DeleteDraftRemoval forgets a removal the server carried out.
func (s *MessageStore) DeleteDraftRemoval(ctx context.Context, id int64) error {
	if err := s.queries.DraftRemovalDelete(ctx, s.db.writer, id); err != nil {
		return fmt.Errorf("delete draft removal: %w", err)
	}

	return nil
}
