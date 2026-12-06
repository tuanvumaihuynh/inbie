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
	ErrSendFromAlias         = apperr.FailedPrecondition("Sending from aliases comes with Spaces")
	ErrNoRecipients          = apperr.Invalid("a message needs at least one recipient")
	ErrNoAnsweredMessage     = apperr.Invalid("a reply or a forward needs the message it answers or passes on")
	ErrUnknownSendKind       = apperr.Invalid("send kind is required")
	ErrMessageNotFound       = apperr.NotFound("message not found")
	ErrNoSMTPServer          = apperr.FailedPrecondition("this account has no SMTP server; remove it and add it again to send from it")
	ErrOutboxMessageNotFound = apperr.NotFound("the message is no longer in the outbox")
	ErrSendStarted           = apperr.FailedPrecondition("the message is being sent and can no longer be taken back")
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
// it answers or passes on.
type SendParams struct {
	Kind      SendKind
	MessageID *domain.MessageID
	// From is an account's own address.
	From    string
	To      []domain.Address
	Cc      []domain.Address
	Bcc     []domain.Address
	Subject string
	Body    string
}

// Send puts a message in the outbox, where it waits for the send delay before the
// account's sync sends it. A reply quotes the message it answers below the body and a
// forward passes it on. It sends only from an account's own address: a From that is
// not one, or a reply to mail that came to another address, fails with
// ErrSendFromAlias.
func (s *Service) Send(ctx context.Context, params SendParams) (domain.OutboxMessage, error) {
	if params.Kind < SendKindNew || params.Kind > SendKindForward {
		return domain.OutboxMessage{}, ErrUnknownSendKind
	}

	account, err := s.sendingAccount(ctx, params.From)
	if err != nil {
		return domain.OutboxMessage{}, err
	}

	recipients, err := recipientsOf(params)
	if err != nil {
		return domain.OutboxMessage{}, err
	}

	compose := mime.ComposeParams{
		From:    domain.Address{Email: account.Email},
		To:      params.To,
		Cc:      params.Cc,
		Subject: strings.TrimSpace(params.Subject),
		Body:    params.Body,
		Date:    s.now(),
	}

	var answers *domain.MessageID
	if params.Kind != SendKindNew {
		if err := s.answer(ctx, account, params, &compose); err != nil {
			return domain.OutboxMessage{}, err
		}

		if params.Kind == SendKindReply {
			answers = params.MessageID
		}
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

	return message, nil
}

// sendingAccount returns the account whose own address from is.
func (s *Service) sendingAccount(ctx context.Context, from string) (domain.Account, error) {
	accounts, err := s.accountStore.ListAccounts(ctx)
	if err != nil {
		return domain.Account{}, fmt.Errorf("list accounts: %w", err)
	}

	i := slices.IndexFunc(accounts, func(a domain.Account) bool { return strings.EqualFold(a.Email, strings.TrimSpace(from)) })
	if i < 0 {
		return domain.Account{}, ErrSendFromAlias
	}

	if accounts[i].SMTPHost == "" {
		return domain.Account{}, ErrNoSMTPServer
	}

	return accounts[i], nil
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
func (s *Service) answer(ctx context.Context, account domain.Account, params SendParams, compose *mime.ComposeParams) error {
	if params.MessageID == nil {
		return ErrNoAnsweredMessage
	}

	earlier, err := s.messageStore.GetMessageByID(ctx, *params.MessageID)
	if err != nil {
		if errors.Is(err, domain.ErrMessageNotFound) {
			return ErrMessageNotFound
		}

		return fmt.Errorf("get message: %w", err)
	}

	if earlier.AccountID != account.ID {
		return ErrSendFromAlias
	}

	// A reply goes from the address the mail came to; until Spaces, that must be the
	// account's own.
	if to := addressesOf(earlier, domain.AddressKindDeliveredTo); params.Kind == SendKindReply && len(to) > 0 && !sameMailbox(to[0].Email, account.Email) {
		return ErrSendFromAlias
	}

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

	return nil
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

// sameMailbox reports whether two addresses reach the same mailbox, ignoring case and a
// +tag after the local part.
func sameMailbox(a, b string) bool {
	return strings.EqualFold(baseAddress(a), baseAddress(b))
}

func baseAddress(email string) string {
	local, domainPart, ok := strings.Cut(email, "@")
	if !ok {
		return email
	}

	local, _, _ = strings.Cut(local, "+")

	return local + "@" + domainPart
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
