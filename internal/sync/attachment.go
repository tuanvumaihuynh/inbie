package sync

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
	"github.com/tuanvumaihuynh/inbie/internal/mime"
)

// attachmentFetches is how many attachments are fetched from the servers at once, so a
// message with many inline images does not open a connection for each.
const attachmentFetches = 2

// attachmentCache keeps the decoded attachments fetched from the servers, one file
// each, at <dir>/<account id>/<message id>/<part number>.
type attachmentCache struct {
	dir    string
	logger *slog.Logger
}

func (c attachmentCache) accountDir(accountID domain.AccountID) string {
	return filepath.Join(c.dir, strconv.FormatInt(int64(accountID), 10))
}

func (c attachmentCache) messageDir(accountID domain.AccountID, messageID domain.MessageID) string {
	return filepath.Join(c.accountDir(accountID), strconv.FormatInt(int64(messageID), 10))
}

// deleteMessages deletes the files of the messages with ids. A file that cannot be
// deleted is logged and left.
func (c attachmentCache) deleteMessages(accountID domain.AccountID, ids []domain.MessageID) {
	for _, id := range ids {
		if err := os.RemoveAll(c.messageDir(accountID, id)); err != nil {
			c.logger.Warn("delete cached attachments failed",
				slog.Int64("message_id", int64(id)),
				slog.Any("error", err),
			)
		}
	}
}

// deleteAccountsExcept deletes the files of every account not in kept, such as one
// removed while the core was stopped.
func (c attachmentCache) deleteAccountsExcept(kept map[domain.AccountID]bool) {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			c.logger.Warn("read attachment cache failed", slog.Any("error", err))
		}

		return
	}

	for _, entry := range entries {
		id, err := strconv.ParseInt(entry.Name(), 10, 64)
		if err != nil || kept[domain.AccountID(id)] {
			continue
		}

		if err := os.RemoveAll(filepath.Join(c.dir, entry.Name())); err != nil {
			c.logger.Warn("delete cached attachments failed",
				slog.Int64("account_id", id),
				slog.Any("error", err),
			)
		}
	}
}

// OpenAttachment opens the decoded file of an attachment, fetching its part from the
// server first when it is not cached. It returns domain.ErrMessageNotFound when the
// message is gone, and domain.ErrAttachmentNotOnServer when no mailbox on the server
// holds it yet, as before a move reaches the server.
func (s *Service) OpenAttachment(ctx context.Context, attachment domain.Attachment) (*os.File, error) {
	message, err := s.messageStore.GetMessageByID(ctx, attachment.MessageID)
	if err != nil {
		return nil, fmt.Errorf("get message: %w", err)
	}

	path := filepath.Join(s.attachments.messageDir(message.AccountID, message.ID), attachment.Part)
	f, err := os.Open(path)
	if err == nil {
		return f, nil
	}

	if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("open cached attachment: %w", err)
	}

	select {
	case s.attachmentFetches <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-s.attachmentFetches }()

	if err := s.fetchAttachment(ctx, message.AccountID, attachment, path); err != nil {
		return nil, err
	}

	f, err = os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open fetched attachment: %w", err)
	}

	return f, nil
}

// fetchAttachment fetches an attachment's part from a mailbox that holds its message,
// undoes its transfer encoding, and saves it at path.
func (s *Service) fetchAttachment(ctx context.Context, accountID domain.AccountID, attachment domain.Attachment, path string) error {
	partPath, ok := mime.ParsePartNumber(attachment.Part)
	if !ok {
		return fmt.Errorf("attachment part %q is not a part number", attachment.Part)
	}

	locations, err := s.messageStore.ListMessageLocations(ctx, attachment.MessageID)
	if err != nil {
		return fmt.Errorf("list message locations: %w", err)
	}

	mailboxes, err := s.mailboxStore.ListMailboxesByAccount(ctx, accountID)
	if err != nil {
		return fmt.Errorf("list mailboxes: %w", err)
	}

	paths := map[domain.MailboxID]string{}
	for _, mb := range mailboxes {
		paths[mb.ID] = mb.Path
	}

	var from *domain.Location
	for _, l := range locations {
		if _, ok := paths[l.MailboxID]; ok && l.UID > 0 {
			from = &l

			break
		}
	}

	if from == nil {
		return domain.ErrAttachmentNotOnServer
	}

	account, err := s.accountStore.GetAccountByID(ctx, accountID)
	if err != nil {
		return fmt.Errorf("get account: %w", err)
	}

	a := newAccountSync(s, account, func() {})
	client, err := a.connect(ctx)
	if err != nil {
		return err
	}
	defer a.disconnect(ctx, client)

	if _, err := client.ExamineMailbox(ctx, paths[from.MailboxID]); err != nil {
		return err
	}

	uid := uidFromInt(from.UID)
	structures, err := client.FetchStructures(ctx, []uint32{uid})
	if err != nil {
		return err
	}

	part, ok := structures[uid].Find(partPath)
	if !ok {
		return domain.ErrAttachmentNotOnServer
	}

	return saveAttachment(path, part.Encoding, func(w io.Writer) error {
		return client.WritePart(ctx, imap.WritePartParams{UID: uid, Path: partPath, Writer: w})
	})
}

// saveAttachment saves the part write writes, decoded from encoding, at path. The file
// shows at path only once it is whole.
func saveAttachment(path, encoding string, write func(io.Writer) error) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create attachment dir: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".fetching-*")
	if err != nil {
		return fmt.Errorf("create attachment file: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()

	pr, pw := io.Pipe()
	written := make(chan error, 1)
	go func() {
		err := write(pw)
		pw.CloseWithError(err)
		written <- err
	}()

	_, copyErr := io.Copy(tmp, mime.DecodeTransferEncoding(encoding, pr))
	pr.CloseWithError(copyErr)
	if err := <-written; err != nil {
		return err
	}

	if copyErr != nil {
		return fmt.Errorf("decode attachment: %w", copyErr)
	}

	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close attachment file: %w", err)
	}

	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("save attachment file: %w", err)
	}

	return nil
}
