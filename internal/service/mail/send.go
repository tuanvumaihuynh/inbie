package mail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/mime"
)

// The errors Send and CancelSend return to clients.
var (
	ErrSendFromAlias         = apperr.FailedPrecondition("mail can go only from your accounts' addresses and the addresses your Spaces cover")
	ErrSendFromOtherAccount  = apperr.FailedPrecondition("a reply or a forward goes from the account that received the message")
	ErrNoAccountForAlias     = apperr.FailedPrecondition("no account has received mail at this address yet, so it is not clear which account sends from it")
	ErrNoRecipients          = apperr.Invalid("a message needs at least one recipient")
	ErrNoAnsweredMessage     = apperr.Invalid("a reply or a forward needs the message it answers or passes on")
	ErrUnknownSendKind       = apperr.Invalid("send kind is required")
	ErrMessageNotFound       = apperr.NotFound("message not found")
	ErrNoSMTPServer          = apperr.FailedPrecondition("this account has no SMTP server; remove it and add it again to send from it")
	ErrOutboxMessageNotFound = apperr.NotFound("the message is no longer in the outbox")
	ErrSendStarted           = apperr.FailedPrecondition("the message is being sent and can no longer be taken back")
	ErrAttachmentsTooLarge   = apperr.Invalid("Attachments can be up to 25 MB in all.")
	ErrNoAttachmentSource    = apperr.Invalid("an attachment needs a path, or a message id and an attachment id")
	ErrForwardedNotFetched   = apperr.Unavailable("the attachments of the forwarded message are not downloaded yet; try again once it syncs")
)

// SendKind is what a message to send is.
type SendKind int

// The kinds of message Send takes. A reply covers a reply to all.
const (
	SendKindNew SendKind = iota + 1
	SendKindReply
	SendKindForward
)

// SendParams is a plain-text message to send. A reply or a forward names the message
// it answers or passes on. DraftID is the draft it was written in, nil for none.
type SendParams struct {
	Kind      SendKind
	MessageID *domain.MessageID
	// From is an account's own address or an address a Space covers.
	From        string
	To          []domain.Address
	Cc          []domain.Address
	Bcc         []domain.Address
	Subject     string
	Body        string
	Attachments []OutgoingAttachment
	DraftID     *domain.MessageID
}

// Send puts a message in the outbox, where it waits for the send delay before the
// account's sync sends it. A reply quotes the message it answers below the body and a
// forward passes it on with its attachments. From is an account's own address or an
// address a Space covers; sendingAccount picks the account it leaves through. The From
// header is that address, and the account's own address is the envelope sender. The
// draft the message was written in is deleted once the message is in the outbox.
func (s *Service) Send(ctx context.Context, params SendParams) (domain.OutboxMessage, error) {
	if params.Kind < SendKindNew || params.Kind > SendKindForward {
		return domain.OutboxMessage{}, ErrUnknownSendKind
	}

	var earlier *domain.Message
	if params.Kind != SendKindNew {
		m, err := s.earlierMessage(ctx, params.MessageID)
		if err != nil {
			return domain.OutboxMessage{}, err
		}

		earlier = &m
	}

	account, from, err := s.sendingAccount(ctx, params.From, earlier)
	if err != nil {
		return domain.OutboxMessage{}, err
	}

	recipients, err := recipientsOf(params)
	if err != nil {
		return domain.OutboxMessage{}, err
	}

	compose := mime.ComposeParams{
		From:    domain.Address{Email: from},
		To:      params.To,
		Cc:      params.Cc,
		Subject: strings.TrimSpace(params.Subject),
		Body:    params.Body,
		Date:    s.now(),
	}

	var answers *domain.MessageID
	if earlier != nil {
		s.answer(ctx, *earlier, params, &compose)
		if params.Kind == SendKindReply {
			answers = params.MessageID
		}
	}

	attachments := params.Attachments
	if params.Kind == SendKindForward {
		forwarded, err := s.forwardedAttachments(ctx, *params.MessageID)
		if err != nil {
			return domain.OutboxMessage{}, err
		}

		attachments = slices.Concat(attachments, forwarded)
	}

	compose.Attachments, err = s.readAttachments(ctx, attachments)
	if err != nil {
		return domain.OutboxMessage{}, err
	}

	compose.MessageID, err = mime.NewMessageID(account.Email)
	if err != nil {
		return domain.OutboxMessage{}, fmt.Errorf("new message id: %w", err)
	}

	raw, err := mime.Compose(compose)
	if err != nil {
		return domain.OutboxMessage{}, fmt.Errorf("compose message: %w", err)
	}

	cfg, _ := s.configService.Current()
	message := domain.OutboxMessage{
		AccountID:  account.ID,
		From:       account.Email,
		To:         params.To,
		Subject:    compose.Subject,
		Recipients: recipients,
		Raw:        raw,
		Answers:    answers,
		SendAt:     compose.Date.Add(cfg.SendDelayOrDefault()).UTC().Truncate(time.Millisecond),
	}

	message.ID, err = s.outboxStore.CreateOutboxMessage(ctx, message)
	if err != nil {
		return domain.OutboxMessage{}, fmt.Errorf("create outbox message: %w", err)
	}

	s.syncService.OutboxChanged(account.ID)

	if params.DraftID != nil {
		if err := s.DeleteDraft(ctx, *params.DraftID); err != nil && !errors.Is(err, ErrDraftNotFound) {
			s.logger.WarnContext(ctx, "draft of a sent message not deleted",
				slog.Int64("draft_id", int64(*params.DraftID)),
				slog.Any("error", err),
			)
		}
	}

	return message, nil
}

// earlierMessage returns the message a reply answers or a forward passes on.
func (s *Service) earlierMessage(ctx context.Context, id *domain.MessageID) (domain.Message, error) {
	if id == nil {
		return domain.Message{}, ErrNoAnsweredMessage
	}

	m, err := s.messageStore.GetMessageByID(ctx, *id)
	if err != nil {
		if errors.Is(err, domain.ErrMessageNotFound) {
			return domain.Message{}, ErrMessageNotFound
		}

		return domain.Message{}, fmt.Errorf("get message: %w", err)
	}

	return m, nil
}

// sendingAccount returns fromAccount's account and From header when the account can send.
func (s *Service) sendingAccount(ctx context.Context, from string, earlier *domain.Message) (domain.Account, string, error) {
	account, header, err := s.fromAccount(ctx, from, earlier)
	if err != nil {
		return domain.Account{}, "", err
	}

	if account.SMTPHost == "" {
		return domain.Account{}, "", ErrNoSMTPServer
	}

	return account, header, nil
}

// fromAccount returns the account a message from the address leaves through, and the
// address as the From header writes it. An account's own address leaves through that
// account. An address a Space covers leaves through the account of the earlier message
// of a reply or a forward; for a new message, through the account that most recently
// received mail at it, else the only account.
func (s *Service) fromAccount(ctx context.Context, from string, earlier *domain.Message) (domain.Account, string, error) {
	accounts, err := s.accountStore.ListAccounts(ctx)
	if err != nil {
		return domain.Account{}, "", fmt.Errorf("list accounts: %w", err)
	}

	from = strings.TrimSpace(from)
	own := slices.IndexFunc(accounts, func(a domain.Account) bool { return strings.EqualFold(a.Email, from) })
	if own < 0 && !s.spaceCovers(from) {
		return domain.Account{}, "", ErrSendFromAlias
	}

	var i int
	switch {
	case earlier != nil:
		i = slices.IndexFunc(accounts, func(a domain.Account) bool { return a.ID == earlier.AccountID })
		if i < 0 {
			return domain.Account{}, "", ErrMessageNotFound
		}

		if own >= 0 && own != i {
			return domain.Account{}, "", ErrSendFromOtherAccount
		}
	case own >= 0:
		i = own
	default:
		i, err = s.latestReceivingAccount(ctx, accounts, from)
		if err != nil {
			return domain.Account{}, "", err
		}
	}

	if own >= 0 {
		return accounts[i], accounts[own].Email, nil
	}

	return accounts[i], strings.ToLower(from), nil
}

// spaceCovers reports whether from is a whole address that a Space covers.
func (s *Service) spaceCovers(from string) bool {
	parsed, err := mail.ParseAddress(from)
	if err != nil || parsed.Address != from || strings.HasPrefix(from, "*@") {
		return false
	}

	cfg, _ := s.configService.Current()
	_, ok := cfg.SpaceOf(from)

	return ok
}

// latestReceivingAccount returns the index in accounts of the account that most recently
// received mail at from, or of the only account when none did.
func (s *Service) latestReceivingAccount(ctx context.Context, accounts []domain.Account, from string) (int, error) {
	id, err := s.messageStore.GetLatestReceivingAccountID(ctx, from)
	if err != nil {
		if errors.Is(err, domain.ErrNoMailReceivedAt) {
			if len(accounts) == 1 {
				return 0, nil
			}

			return 0, ErrNoAccountForAlias
		}

		return 0, fmt.Errorf("get latest receiving account: %w", err)
	}

	i := slices.IndexFunc(accounts, func(a domain.Account) bool { return a.ID == id })
	if i < 0 {
		return 0, ErrNoAccountForAlias
	}

	return i, nil
}

// recipientsOf checks the addresses and returns each once, Bcc included.
func recipientsOf(params SendParams) ([]string, error) {
	var recipients []string
	for _, a := range slices.Concat(params.To, params.Cc, params.Bcc) {
		parsed, err := mail.ParseAddress(a.Email)
		if err != nil || parsed.Address != strings.TrimSpace(a.Email) {
			return nil, apperr.Invalid(fmt.Sprintf("%q is not an email address", a.Email))
		}

		email := strings.ToLower(parsed.Address)
		if !slices.Contains(recipients, email) {
			recipients = append(recipients, email)
		}
	}

	if len(recipients) == 0 {
		return nil, ErrNoRecipients
	}

	return recipients, nil
}

// quoteBodyTimeout limits how long Send waits for the body of the message it quotes.
const quoteBodyTimeout = 15 * time.Second

// answer fills in what a reply or a forward takes from the earlier message: the
// threading headers, the subject when none is given, and the quoted or forwarded text.
func (s *Service) answer(ctx context.Context, earlier domain.Message, params SendParams, compose *mime.ComposeParams) {
	if earlier.MessageIDHeader != nil {
		compose.InReplyTo = earlier.MessageIDHeader
		compose.References = append(slices.Clone(earlier.References), *earlier.MessageIDHeader)
	}

	prefix := "Re: "
	if params.Kind == SendKindForward {
		prefix = "Fwd: "
	}

	if compose.Subject == "" {
		compose.Subject = prefix + domain.BaseSubject(earlier.Subject)
	}

	body := s.earlierBody(ctx, earlier)
	if params.Kind == SendKindForward {
		compose.Body = strings.TrimRight(params.Body, "\n") + "\n\n" + s.forwarded(earlier, body)
	} else {
		compose.Body = strings.TrimRight(params.Body, "\n") + "\n\n" + s.quoted(earlier, body)
	}
}

// earlierBody returns the text of the earlier message, fetching it when it is not
// stored yet, or an empty string when it cannot be had.
func (s *Service) earlierBody(ctx context.Context, earlier domain.Message) string {
	body, err := s.messageStore.GetMessageBody(ctx, earlier.ID)
	if errors.Is(err, domain.ErrMessageBodyNotFound) {
		fetchCtx, cancel := context.WithTimeout(ctx, quoteBodyTimeout)
		defer cancel()

		if fetchErr := s.syncService.FetchThreadBodies(fetchCtx, earlier.ThreadID); fetchErr == nil {
			body, err = s.messageStore.GetMessageBody(ctx, earlier.ID)
		}
	}

	if err != nil {
		s.logger.WarnContext(ctx, "earlier message sent without its text",
			slog.Int64("message_id", int64(earlier.ID)),
			slog.Any("error", err),
		)

		return ""
	}

	text := strings.TrimRight(body.Text, "\n")
	if body.Quoted != "" {
		text += "\n\n" + strings.TrimRight(body.Quoted, "\n")
	}

	return text
}

// quoted returns the earlier message as a reply quotes it: an attribution line, then
// each line after "> ".
func (s *Service) quoted(earlier domain.Message, text string) string {
	from := "someone"
	if senders := addressesOf(earlier, domain.AddressKindFrom); len(senders) > 0 {
		from = formatAddress(senders[0])
	}

	var b strings.Builder
	fmt.Fprintf(&b, "On %s, %s wrote:\n", s.formatDate(earlier), from)
	for line := range strings.SplitSeq(text, "\n") {
		if line == "" {
			b.WriteString(">\n")
		} else {
			b.WriteString("> " + line + "\n")
		}
	}

	return b.String()
}

// forwarded returns the earlier message as a forward passes it on: its headers, then
// its text.
func (s *Service) forwarded(earlier domain.Message, text string) string {
	var b strings.Builder
	b.WriteString("---------- Forwarded message ---------\n")
	fmt.Fprintf(&b, "From: %s\n", joinAddresses(addressesOf(earlier, domain.AddressKindFrom)))

	fmt.Fprintf(&b, "Date: %s\n", s.formatDate(earlier))
	fmt.Fprintf(&b, "Subject: %s\n", earlier.Subject)
	fmt.Fprintf(&b, "To: %s\n", joinAddresses(addressesOf(earlier, domain.AddressKindTo)))
	if cc := addressesOf(earlier, domain.AddressKindCc); len(cc) > 0 {
		fmt.Fprintf(&b, "Cc: %s\n", joinAddresses(cc))
	}

	b.WriteString("\n" + text + "\n")

	return b.String()
}

func (s *Service) formatDate(m domain.Message) string {
	at := m.ReceivedAt
	if m.SentAt != nil {
		at = *m.SentAt
	}

	return at.In(s.location).Format("Mon, Jan 2, 2006 at 15:04")
}

func addressesOf(m domain.Message, kind domain.AddressKind) []domain.Address {
	var out []domain.Address
	for _, a := range m.Addresses {
		if a.Kind == kind {
			out = append(out, a)
		}
	}

	return out
}

func formatAddress(a domain.Address) string {
	if a.Name == "" {
		return a.Email
	}

	return a.Name + " <" + a.Email + ">"
}

func joinAddresses(addresses []domain.Address) string {
	parts := make([]string, len(addresses))
	for i, a := range addresses {
		parts[i] = formatAddress(a)
	}

	return strings.Join(parts, ", ")
}

// CancelSend takes a message out of the outbox before it leaves.
func (s *Service) CancelSend(ctx context.Context, id domain.OutboxID) error {
	if err := s.outboxStore.DeleteWaitingOutboxMessage(ctx, id); err != nil {
		switch {
		case errors.Is(err, domain.ErrOutboxMessageNotFound):
			return ErrOutboxMessageNotFound
		case errors.Is(err, domain.ErrOutboxMessageSending):
			return ErrSendStarted
		default:
			return fmt.Errorf("delete outbox message: %w", err)
		}
	}

	s.syncService.PublishOutbox()

	return nil
}

// ListOutbox returns every message in the outbox, the next to leave first.
func (s *Service) ListOutbox(ctx context.Context) ([]domain.OutboxMessage, error) {
	messages, err := s.outboxStore.ListOutboxMessages(ctx)
	if err != nil {
		return nil, fmt.Errorf("list outbox messages: %w", err)
	}

	return messages, nil
}
