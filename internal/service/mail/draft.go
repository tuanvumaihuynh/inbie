package mail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/mime"
	inbiesync "github.com/tuanvumaihuynh/inbie/internal/sync"
)

// The errors the draft methods return to clients.
var (
	ErrDraftNotFound      = apperr.NotFound("draft not found")
	ErrNoDraftsMailbox    = apperr.FailedPrecondition("the account has no Drafts mailbox")
	ErrDraftNotDownloaded = apperr.Unavailable("the draft's text is not downloaded yet; try again once it syncs")
)

var draftKinds = map[SendKind]domain.DraftKind{
	SendKindNew:     domain.DraftKindNew,
	SendKindReply:   domain.DraftKindReply,
	SendKindForward: domain.DraftKindForward,
}

// SaveDraftParams is a version of a draft: what Send takes, and the draft it replaces,
// nil for a new draft.
type SaveDraftParams struct {
	DraftID     *domain.MessageID
	Kind        SendKind
	MessageID   *domain.MessageID
	From        string
	To          []domain.Address
	Cc          []domain.Address
	Bcc         []domain.Address
	Subject     string
	Body        string
	Attachments []OutgoingAttachment
}

// Draft is a draft with what can be edited of it. Body is plain text without the
// earlier mail a reply quotes, and Attachments are its files.
type Draft struct {
	Draft       domain.Draft
	From        string
	To          []domain.Address
	Cc          []domain.Address
	Bcc         []domain.Address
	Subject     string
	Body        string
	Attachments []domain.Attachment
	SavedAt     time.Time
}

// SaveDraft keeps a draft in its account's Drafts mailbox, replacing its earlier
// version, which the person may have written in another account. The Drafts view lists
// it at once, and the account's sync sends it to the server once saves pause. A reply
// or a forward keeps the threading of the mail it answers, but quotes nothing: Send
// adds the quote. From takes what Send takes and picks the account the same way.
func (s *Service) SaveDraft(ctx context.Context, params SaveDraftParams) (Draft, error) {
	kind, ok := draftKinds[params.Kind]
	if !ok {
		return Draft{}, ErrUnknownSendKind
	}

	var earlier *domain.Message
	if kind != domain.DraftKindNew {
		m, err := s.earlierMessage(ctx, params.MessageID)
		if err != nil {
			return Draft{}, err
		}

		earlier = &m
	}

	account, from, err := s.fromAccount(ctx, params.From, earlier)
	if err != nil {
		return Draft{}, err
	}

	mailbox, err := s.draftsMailbox(ctx, account)
	if err != nil {
		return Draft{}, err
	}

	id, replaced, err := s.draftToReplace(ctx, params.DraftID, account.ID)
	if err != nil {
		return Draft{}, err
	}

	now := s.now().UTC().Truncate(time.Millisecond)
	compose := mime.ComposeParams{
		From:    domain.Address{Email: from},
		To:      params.To,
		Cc:      params.Cc,
		Bcc:     params.Bcc,
		Subject: strings.TrimSpace(params.Subject),
		Body:    params.Body,
		Date:    now,
	}

	var answers *domain.MessageID
	if earlier != nil {
		answers = &earlier.ID
		if earlier.MessageIDHeader != nil {
			compose.InReplyTo = earlier.MessageIDHeader
			compose.References = append(slices.Clone(earlier.References), *earlier.MessageIDHeader)
		}
	}

	compose.Attachments, err = s.readAttachments(ctx, params.Attachments)
	if err != nil {
		return Draft{}, err
	}

	compose.MessageID, err = mime.NewMessageID(account.Email)
	if err != nil {
		return Draft{}, fmt.Errorf("new message id: %w", err)
	}

	raw, err := mime.Compose(compose)
	if err != nil {
		return Draft{}, fmt.Errorf("compose draft: %w", err)
	}

	version := domain.DraftVersion{
		ID:        id,
		Kind:      kind,
		Answers:   answers,
		Message:   draftMessage(account, compose, int64(len(raw))),
		Body:      domain.MessageBody{Text: params.Body},
		MailboxID: mailbox.ID,
		Raw:       raw,
		SavedAt:   now,
	}
	files := map[string][]byte{}
	for i, f := range compose.Attachments {
		part := mime.ComposedPart(i)
		files[part] = f.Data
		version.Body.Attachments = append(version.Body.Attachments, domain.Attachment{
			Part:     part,
			Name:     f.Name,
			MIMEType: f.MIMEType,
			Size:     int64(len(f.Data)),
		})
	}

	saved, err := s.saveDraftVersion(ctx, version, files)
	if err != nil {
		return Draft{}, err
	}

	s.syncService.PublishThreads(saved.Threads)
	s.syncService.DraftSaved(account.ID)

	if replaced != nil {
		if err := s.DeleteDraft(ctx, *replaced); err != nil && !errors.Is(err, ErrDraftNotFound) {
			return Draft{}, fmt.Errorf("delete draft of another account: %w", err)
		}
	}

	for i := range version.Body.Attachments {
		version.Body.Attachments[i].MessageID = saved.Draft.ID
	}

	return Draft{
		Draft:       saved.Draft,
		From:        account.Email,
		To:          params.To,
		Cc:          params.Cc,
		Bcc:         params.Bcc,
		Subject:     compose.Subject,
		Body:        params.Body,
		Attachments: version.Body.Attachments,
		SavedAt:     now,
	}, nil
}

// saveDraftVersion keeps version and caches its files, by part number.
func (s *Service) saveDraftVersion(ctx context.Context, version domain.DraftVersion, files map[string][]byte) (domain.SavedDraft, error) {
	s.draftMu.Lock()
	defer s.draftMu.Unlock()

	saved, err := s.messageStore.SaveDraft(ctx, version)
	if err != nil {
		if errors.Is(err, domain.ErrDraftNotFound) {
			return domain.SavedDraft{}, ErrDraftNotFound
		}

		return domain.SavedDraft{}, fmt.Errorf("save draft: %w", err)
	}

	err = s.syncService.PutAttachments(inbiesync.PutAttachmentsParams{
		AccountID: saved.Draft.AccountID,
		MessageID: saved.Draft.ID,
		Files:     files,
	})
	if err != nil {
		s.logger.WarnContext(ctx, "draft attachments not cached; they open once the server has the draft",
			slog.Int64("draft_id", int64(saved.Draft.ID)),
			slog.Any("error", err),
		)
	}

	return saved, nil
}

// draftToReplace returns the draft a save replaces: id when it is a draft of the
// account, or else nil with id as the draft of another account to delete after the
// save.
func (s *Service) draftToReplace(ctx context.Context, id *domain.MessageID, accountID domain.AccountID) (*domain.MessageID, *domain.MessageID, error) {
	if id == nil {
		return nil, nil, nil
	}

	draft, err := s.messageStore.GetDraft(ctx, *id)
	if err != nil {
		if errors.Is(err, domain.ErrDraftNotFound) {
			return nil, nil, ErrDraftNotFound
		}

		return nil, nil, fmt.Errorf("get draft: %w", err)
	}

	if draft.AccountID != accountID {
		return nil, id, nil
	}

	return id, nil, nil
}

// draftsMailbox returns the mailbox that lists the account's drafts until the server
// has them: its Drafts mailbox, or All Mail on Gmail, where a label marks drafts.
func (s *Service) draftsMailbox(ctx context.Context, account domain.Account) (domain.Mailbox, error) {
	mailboxes, err := s.mailboxStore.ListMailboxesByAccount(ctx, account.ID)
	if err != nil {
		return domain.Mailbox{}, fmt.Errorf("list mailboxes: %w", err)
	}

	want := domain.MailboxRoleDrafts
	if account.IsGmail() {
		want = domain.MailboxRoleAll
	}

	i := slices.IndexFunc(mailboxes, func(mb domain.Mailbox) bool { return mb.Role != nil && *mb.Role == want })
	if i < 0 {
		return domain.Mailbox{}, ErrNoDraftsMailbox
	}

	return mailboxes[i], nil
}

// draftMessage returns the message the Drafts view lists for a draft composed from
// compose: read, with the drafts label on Gmail.
func draftMessage(account domain.Account, compose mime.ComposeParams, size int64) domain.Message {
	message := domain.Message{
		AccountID:       account.ID,
		MessageIDHeader: &compose.MessageID,
		InReplyTo:       compose.InReplyTo,
		References:      compose.References,
		Subject:         compose.Subject,
		Addresses:       []domain.Address{{Kind: domain.AddressKindFrom, Email: compose.From.Email}},
		SentAt:          &compose.Date,
		ReceivedAt:      compose.Date,
		Size:            size,
		Flags:           domain.MessageFlags{Seen: true},
		HasAttachments:  len(compose.Attachments) > 0,
	}

	for _, group := range []struct {
		kind      domain.AddressKind
		addresses []domain.Address
	}{
		{domain.AddressKindTo, compose.To},
		{domain.AddressKindCc, compose.Cc},
		{domain.AddressKindBcc, compose.Bcc},
	} {
		for _, a := range group.addresses {
			if a.Email != "" {
				message.Addresses = append(message.Addresses, domain.Address{Kind: group.kind, Email: a.Email, Name: a.Name})
			}
		}
	}

	if account.IsGmail() {
		message.LabelRoles = []domain.MailboxRole{domain.MailboxRoleDrafts}
	}

	return message
}

// GetDraft returns what can be edited of a draft, also one another app wrote: that one
// is a new message, its text with the mail it quotes. A body not downloaded yet is
// fetched first.
func (s *Service) GetDraft(ctx context.Context, id domain.MessageID) (Draft, error) {
	draft, err := s.messageStore.GetDraft(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrDraftNotFound) {
			return Draft{}, ErrDraftNotFound
		}

		return Draft{}, fmt.Errorf("get draft: %w", err)
	}

	message, err := s.messageStore.GetMessageByID(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrMessageNotFound) {
			return Draft{}, ErrDraftNotFound
		}

		return Draft{}, fmt.Errorf("get message: %w", err)
	}

	body, err := s.messageStore.GetMessageBody(ctx, id)
	if errors.Is(err, domain.ErrMessageBodyNotFound) {
		fetchCtx, cancel := context.WithTimeout(ctx, bodyFetchTimeout)
		fetchErr := s.syncService.FetchThreadBodies(fetchCtx, message.ThreadID)
		cancel()
		if fetchErr != nil {
			return Draft{}, ErrDraftNotDownloaded
		}

		body, err = s.messageStore.GetMessageBody(ctx, id)
	}
	if err != nil {
		if errors.Is(err, domain.ErrMessageBodyNotFound) {
			return Draft{}, ErrDraftNotDownloaded
		}

		if errors.Is(err, domain.ErrMessageNotFound) {
			return Draft{}, ErrDraftNotFound
		}

		return Draft{}, fmt.Errorf("get message body: %w", err)
	}

	res := Draft{
		Draft:   draft,
		To:      addressesOf(message, domain.AddressKindTo),
		Cc:      addressesOf(message, domain.AddressKindCc),
		Bcc:     addressesOf(message, domain.AddressKindBcc),
		Subject: message.Subject,
		Body:    body.Text,
		SavedAt: message.ReceivedAt,
	}
	if from := addressesOf(message, domain.AddressKindFrom); len(from) > 0 {
		res.From = from[0].Email
	}

	if body.Quoted != "" {
		res.Body = strings.TrimRight(body.Text, "\n") + "\n\n" + body.Quoted
	}

	for _, a := range body.Attachments {
		if !a.Inline {
			res.Attachments = append(res.Attachments, a)
		}
	}

	return res, nil
}

// DeleteDraft deletes a draft here, and from the server through the account's sync.
func (s *Service) DeleteDraft(ctx context.Context, id domain.MessageID) error {
	s.draftMu.Lock()
	defer s.draftMu.Unlock()

	change, err := s.messageStore.DeleteDraft(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrDraftNotFound) {
			return ErrDraftNotFound
		}

		return fmt.Errorf("delete draft: %w", err)
	}

	for _, accountID := range change.Accounts {
		s.syncService.DeleteAttachments(accountID, []domain.MessageID{id})
	}

	s.syncService.PublishThreads(change.Threads)
	s.syncService.ChangesQueued(change.Accounts)

	return nil
}
