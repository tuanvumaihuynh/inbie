package sync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	goimap "github.com/emersion/go-imap/v2"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
	"github.com/tuanvumaihuynh/inbie/internal/service/account"
	"github.com/tuanvumaihuynh/inbie/internal/smtp"
)

// outboxRetryDelay is how long a message waits after a send that may pass next time,
// such as one the network broke.
const outboxRetryDelay = time.Minute

// outboxIdleWait is how long the outbox loop sleeps with nothing due. A new message
// wakes it sooner.
const outboxIdleWait = time.Hour

// errNoSMTPServer fails a message of an account added before Inbie could send.
var errNoSMTPServer = errors.New("this account has no SMTP server; remove it and add it again to send from it")

// runOutbox sends the account's messages as each comes due, until ctx ends.
func (a *accountSync) runOutbox(ctx context.Context) {
	delay := a.s.cfg.MinRetryDelay
	for {
		wait, err := a.sendDue(ctx)
		if ctx.Err() != nil {
			return
		}

		if err != nil {
			a.logger.WarnContext(ctx, "outbox failed",
				slog.Any("error", err),
				slog.Duration("retry_in", delay),
			)
			wait = delay
			delay = min(delay*2, a.s.cfg.MaxRetryDelay)
		} else {
			delay = a.s.cfg.MinRetryDelay
		}

		select {
		case <-ctx.Done():
			return
		case <-a.outboxWanted:
		case <-time.After(wait):
		}
	}
}

// sendDue sends every message that is due and returns how long until the next one.
func (a *accountSync) sendDue(ctx context.Context) (time.Duration, error) {
	for {
		message, err := a.s.outboxStore.ClaimDueOutboxMessage(ctx, a.account.ID, time.Now())
		if err != nil {
			if errors.Is(err, domain.ErrOutboxMessageNotFound) {
				break
			}

			return 0, fmt.Errorf("claim outbox message: %w", err)
		}

		a.s.publishOutbox()
		err = a.send(ctx, message)
		a.s.publishOutbox()
		if err != nil {
			return 0, err
		}
	}

	next, err := a.s.outboxStore.GetNextOutboxSendAt(ctx, a.account.ID)
	if err != nil {
		if errors.Is(err, domain.ErrOutboxMessageNotFound) {
			return outboxIdleWait, nil
		}

		return 0, fmt.Errorf("get next outbox send time: %w", err)
	}

	return max(time.Until(next), 0), nil
}

// send sends one claimed message. A failure is recorded on the message, which waits to
// be tried again, or for good when the server refused it. The error returned is only a
// failure to record that.
func (a *accountSync) send(ctx context.Context, message domain.OutboxMessage) error {
	logger := a.logger.With(slog.Int64("outbox_id", int64(message.ID)))

	if err := a.deliver(ctx, message); err != nil {
		if ctx.Err() != nil {
			return nil
		}

		_, login := errors.AsType[*smtp.LoginError](err)
		_, refused := errors.AsType[*smtp.RefusedError](err)
		failed := login || refused || errors.Is(err, errNoSMTPServer)
		logger.WarnContext(ctx, "message not sent",
			slog.Any("error", err),
			slog.Bool("retry", !failed),
		)

		recordErr := a.s.outboxStore.UpdateOutboxAfterError(ctx, domain.OutboxFailure{
			ID:      message.ID,
			Error:   err.Error(),
			Failed:  failed,
			RetryAt: time.Now().Add(outboxRetryDelay),
		})
		if recordErr != nil {
			return fmt.Errorf("record send error: %w", recordErr)
		}

		return nil
	}

	logger.InfoContext(ctx, "message sent")

	// Gmail files sent mail itself; other servers get a copy in Sent.
	if !a.account.IsGmail() {
		if err := a.fileSent(ctx, message); err != nil {
			logger.WarnContext(ctx, "sent message not filed in Sent", slog.Any("error", err))
		}
	}

	if err := a.s.outboxStore.DeleteOutboxMessage(ctx, message.ID); err != nil {
		return fmt.Errorf("delete sent message: %w", err)
	}

	if message.Answers != nil {
		change, err := a.s.messageStore.SetMessageAnswered(ctx, *message.Answers)
		if err != nil && !errors.Is(err, domain.ErrMessageNotFound) {
			return fmt.Errorf("mark answered: %w", err)
		}

		a.s.publishThreads(change.Threads)
		a.s.ChangesQueued(change.Accounts)
	}

	return nil
}

func (a *accountSync) deliver(ctx context.Context, message domain.OutboxMessage) error {
	if a.account.SMTPHost == "" {
		return errNoSMTPServer
	}

	password, err := a.s.keychain.ReadPassword(account.KeychainAccount(a.account.ID))
	if err != nil {
		return fmt.Errorf("read password: %w", err)
	}

	return a.s.smtpSender.Send(ctx, smtp.SendParams{
		Login: smtp.LoginParams{
			Server: smtp.Server{
				Host:     a.account.SMTPHost,
				Port:     a.account.SMTPPort,
				Security: a.account.SMTPSecurity,
			},
			Username: a.account.Username,
			Password: password,
		},
		From:       message.From,
		Recipients: message.Recipients,
		Message:    message.Raw,
	})
}

// fileSent adds a sent message to the account's Sent mailbox, read.
func (a *accountSync) fileSent(ctx context.Context, message domain.OutboxMessage) error {
	mailboxes, err := a.s.mailboxStore.ListMailboxesByAccount(ctx, a.account.ID)
	if err != nil {
		return fmt.Errorf("list mailboxes: %w", err)
	}

	path := ""
	for _, mb := range mailboxes {
		if mb.Role != nil && *mb.Role == domain.MailboxRoleSent {
			path = mb.Path

			break
		}
	}

	if path == "" {
		return errors.New("the account has no Sent mailbox")
	}

	client, err := a.connect(ctx)
	if err != nil {
		return err
	}
	defer a.disconnect(ctx, client)

	_, err = client.AppendMessage(ctx, imap.AppendParams{
		Path:  path,
		Raw:   message.Raw,
		Flags: []goimap.Flag{goimap.FlagSeen},
		Date:  time.Now(),
	})

	return err
}
