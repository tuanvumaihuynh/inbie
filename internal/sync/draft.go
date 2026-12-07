package sync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	goimap "github.com/emersion/go-imap/v2"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
)

// draftUploadDelay is how long a draft waits after its last save before it goes to the
// server, so a draft saved while the person types goes up once they pause.
const draftUploadDelay = 5 * time.Second

// draftsMailboxName is the folder that keeps the drafts on a server that marks none.
const draftsMailboxName = "Drafts"

// DraftSaved tells the loop of the account with accountID that a draft waits for the
// server. The loop sends it once no save came for the upload delay. It never blocks.
func (s *Service) DraftSaved(accountID domain.AccountID) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if timer, ok := s.draftTimers[accountID]; ok {
		timer.Reset(s.draftUploadDelay)

		return
	}

	s.draftTimers[accountID] = time.AfterFunc(s.draftUploadDelay, func() {
		s.ChangesQueued([]domain.AccountID{accountID})
	})
}

// PutAttachmentsParams are the files of a message the core wrote, such as a draft, by
// part number.
type PutAttachmentsParams struct {
	AccountID domain.AccountID
	MessageID domain.MessageID
	Files     map[string][]byte
}

// PutAttachments replaces the cached attachments of a message with files, so they open
// before the server has the message.
func (s *Service) PutAttachments(params PutAttachmentsParams) error {
	dir := s.attachments.messageDir(params.AccountID, params.MessageID)
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("delete cached attachments: %w", err)
	}

	for part, data := range params.Files {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("create attachment dir: %w", err)
		}

		if err := os.WriteFile(filepath.Join(dir, part), data, 0o600); err != nil {
			return fmt.Errorf("write attachment: %w", err)
		}
	}

	return nil
}

// DeleteAttachments deletes the cached attachments of the messages with ids.
func (s *Service) DeleteAttachments(accountID domain.AccountID, ids []domain.MessageID) {
	s.attachments.deleteMessages(accountID, ids)
}

// setDraftsMailboxes finds where drafts go: draftsPath, the mailbox the server keeps
// them in, and draftsHome, the synced mailbox that lists them, which is All Mail on
// Gmail.
func (a *accountSync) setDraftsMailboxes(listed []imap.Mailbox, mailboxes []*domain.Mailbox) {
	a.draftsPath, a.draftsHome = "", nil
	for _, mb := range listed {
		if !mb.NoSelect && mb.Role != nil && *mb.Role == domain.MailboxRoleDrafts {
			a.draftsPath = mb.Path

			break
		}
	}

	home := domain.MailboxRoleDrafts
	if a.gmail {
		home = domain.MailboxRoleAll
	}

	for _, mb := range mailboxes {
		if mb.Role != nil && *mb.Role == home {
			a.draftsHome = mb
			if !a.gmail {
				a.draftsPath = mb.Path
			}

			break
		}
	}
}

// syncDrafts sends the drafts saved since, each once no save came for the upload delay,
// then deletes the versions they replaced from the server.
func (a *accountSync) syncDrafts(ctx context.Context, client IMAPClient) error {
	if a.draftsPath == "" || a.draftsHome == nil {
		return nil
	}

	a.examined = ""
	uploads, err := a.s.messageStore.ListDraftUploads(ctx, a.account.ID, time.Now().Add(-a.s.draftUploadDelay))
	if err != nil {
		return fmt.Errorf("list draft uploads: %w", err)
	}

	for _, upload := range uploads {
		if err := a.uploadDraft(ctx, client, upload); err != nil {
			return err
		}
	}

	removals, err := a.s.messageStore.ListDraftRemovals(ctx, a.account.ID)
	if err != nil {
		return fmt.Errorf("list draft removals: %w", err)
	}

	for _, removal := range removals {
		if err := a.removeDraft(ctx, client, removal); err != nil {
			return err
		}
	}

	return nil
}

// uploadDraft adds a draft's version to the server's Drafts mailbox and records where it
// went. A version the server refuses stays here and is tried again in the next round. A
// version not found after the append keeps its placeholder until the mailbox sync finds
// the copy by its Message-ID.
func (a *accountSync) uploadDraft(ctx context.Context, client IMAPClient, upload domain.DraftUpload) error {
	logger := a.logger.With(slog.Int64("message_id", int64(upload.MessageID)))
	appended, err := client.AppendMessage(ctx, imap.AppendParams{
		Path:  a.draftsPath,
		Raw:   upload.Raw,
		Flags: []goimap.Flag{goimap.FlagDraft, goimap.FlagSeen},
		Date:  time.Now(),
	})
	if err != nil {
		if !imap.IsRefused(err) {
			return err
		}

		logger.WarnContext(ctx, "server refused a draft, keeping it here", slog.Any("error", err))

		return nil
	}

	uploaded := domain.DraftUploaded{Upload: upload, MailboxID: a.draftsHome.ID}
	uploaded.Location, uploaded.GmailMessageID, err = a.locateDraft(ctx, client, upload, appended)
	if err != nil {
		return err
	}

	if uploaded.Location == nil {
		logger.InfoContext(ctx, "draft not found on the server yet, the mailbox sync will find it")
	}

	threads, err := a.s.messageStore.CompleteDraftUpload(ctx, uploaded)
	if err != nil {
		return fmt.Errorf("complete draft upload: %w", err)
	}

	a.s.publishThreads(threads)

	return nil
}

// locateDraft finds the UID a draft's version has in the mailbox that lists it, and its
// Gmail message ID: from the append when the server named the UID there, or else by its
// Message-ID.
func (a *accountSync) locateDraft(ctx context.Context, client IMAPClient, upload domain.DraftUpload, appended imap.AppendResult) (*domain.Location, *int64, error) {
	home := a.draftsHome
	if appended.UID != 0 && a.draftsPath == home.Path && int64(appended.UIDValidity) == home.UIDValidity {
		return &domain.Location{MailboxID: home.ID, UID: int64(appended.UID), MessageID: upload.MessageID}, nil, nil
	}

	if upload.MessageIDHeader == "" {
		return nil, nil, nil
	}

	if err := client.SelectMailbox(ctx, home.Path); err != nil {
		return nil, nil, err
	}

	uids, err := client.SearchMessageID(ctx, upload.MessageIDHeader)
	if err != nil || len(uids) == 0 {
		return nil, nil, err
	}

	uid := slices.Max(uids)
	location := &domain.Location{MailboxID: home.ID, UID: int64(uid), MessageID: upload.MessageID}
	if !a.gmail {
		return location, nil, nil
	}

	headers, err := client.FetchHeaders(ctx, []uint32{uid})
	if err != nil {
		return nil, nil, err
	}

	if len(headers) == 0 || headers[0].Gmail == nil {
		return location, nil, nil
	}

	return location, &headers[0].Gmail.MessageID, nil
}

// forgetDrafts forgets the draft versions at uids in the Drafts mailbox the server
// deleted, before the next sync of the mailbox would.
func (a *accountSync) forgetDrafts(ctx context.Context, uids []uint32) error {
	gone := make([]int64, len(uids))
	for i, uid := range uids {
		gone[i] = int64(uid)
	}

	threads, err := a.s.messageStore.DeleteLocations(ctx, a.draftsHome.ID, gone)
	if err != nil {
		return fmt.Errorf("delete locations: %w", err)
	}

	a.orphans = true
	a.s.publishThreads(threads)

	return nil
}

// removeDraft deletes a draft's version from the server's Drafts mailbox. One already
// gone is fine. A removal the server refuses stays queued for the next round. A server
// without UIDPLUS keeps the version, since its expunge would also take every other
// message marked deleted there.
func (a *accountSync) removeDraft(ctx context.Context, client IMAPClient, removal domain.DraftRemoval) error {
	if err := client.SelectMailbox(ctx, a.draftsPath); err != nil {
		return err
	}

	uids, err := client.SearchMessageID(ctx, removal.MessageIDHeader)
	if err != nil {
		return err
	}

	if len(uids) > 0 {
		err := client.ExpungeMessages(ctx, uids)
		switch {
		case errors.Is(err, imap.ErrNoUIDPlus):
			a.logger.WarnContext(ctx, "server cannot delete one message, keeping the draft's old version")
		case imap.IsRefused(err):
			a.logger.WarnContext(ctx, "server refused to delete a draft, trying again later", slog.Any("error", err))

			return nil
		case err != nil:
			return err
		case a.draftsPath == a.draftsHome.Path:
			if err := a.forgetDrafts(ctx, uids); err != nil {
				return err
			}
		}
	}

	if err := a.s.messageStore.DeleteDraftRemoval(ctx, removal.ID); err != nil {
		return fmt.Errorf("delete draft removal: %w", err)
	}

	return nil
}
