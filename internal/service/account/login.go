package account

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"strings"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
	"github.com/tuanvumaihuynh/inbie/internal/smtp"
)

// LoginFailureKind is why a login failed.
type LoginFailureKind int

// The reasons a login fails.
const (
	// LoginFailureRefused is a server that refused the username or password.
	LoginFailureRefused LoginFailureKind = iota + 1
	// LoginFailureUnreachable is a server that could not be reached.
	LoginFailureUnreachable
	// LoginFailureTLS is a server whose secure connection failed, such as one with an
	// untrusted certificate or a port that does not speak TLS.
	LoginFailureTLS
)

// LoginFailure is why a login failed, with what to tell the person.
type LoginFailure struct {
	Kind    LoginFailureKind
	Message string
}

// DescribeLoginError says in plain words why a login to host failed. It reports false
// for an error that is not a refused login or a failed connection.
func DescribeLoginError(err error, provider domain.Provider, host string) (LoginFailure, bool) {
	_, imapRefused := errors.AsType[*imap.LoginError](err)
	_, smtpRefused := errors.AsType[*smtp.LoginError](err)

	switch {
	case imapRefused || smtpRefused:
		return LoginFailure{Kind: LoginFailureRefused, Message: refusedMessage(provider)}, true
	case isTLSError(err):
		return LoginFailure{
			Kind:    LoginFailureTLS,
			Message: fmt.Sprintf("Inbie couldn't make a secure connection to %s. Check the server name and port.", host),
		}, true
	case errors.Is(err, imap.ErrConnect), errors.Is(err, smtp.ErrConnect):
		return LoginFailure{
			Kind:    LoginFailureUnreachable,
			Message: fmt.Sprintf("Inbie can't reach %s. Check your internet connection and the server name.", host),
		}, true
	default:
		return LoginFailure{}, false
	}
}

func refusedMessage(provider domain.Provider) string {
	switch provider {
	case domain.ProviderGmail:
		return "Google refused the password. Use an App Password, not your Google password."
	case domain.ProviderICloud:
		return "Apple refused the password. Use an app-specific password, not your Apple Account password."
	default:
		return "The mail server refused the username or password."
	}
}

func isTLSError(err error) bool {
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return true
	}

	if _, ok := errors.AsType[x509.UnknownAuthorityError](err); ok {
		return true
	}

	if _, ok := errors.AsType[x509.HostnameError](err); ok {
		return true
	}

	if _, ok := errors.AsType[x509.CertificateInvalidError](err); ok {
		return true
	}

	if _, ok := errors.AsType[tls.RecordHeaderError](err); ok {
		return true
	}

	_, ok := errors.AsType[tls.AlertError](err)

	return ok
}

// checkLogin logs in to the account's IMAP server, then its SMTP server, with password.
func (s *Service) checkLogin(ctx context.Context, account domain.Account, password string) error {
	checkCtx, cancel := context.WithTimeout(ctx, s.loginTimeout)
	defer cancel()

	mailboxes, err := s.imapDialer.LoginAndListMailboxes(checkCtx, imap.LoginAndListMailboxesParams{
		Server: imap.Server{
			Host:     account.IMAPHost,
			Port:     account.IMAPPort,
			Security: account.IMAPSecurity,
		},
		Username: account.Username,
		Password: password,
	})
	if err != nil {
		return loginError(ctx, checkCtx, err, account, account.IMAPHost)
	}

	if account.IsGmail() {
		if err := checkGmailMailboxes(mailboxes); err != nil {
			return err
		}
	}

	// An account added before Inbie could send has no SMTP server.
	if account.SMTPHost == "" {
		return nil
	}

	err = s.smtpDialer.CheckLogin(checkCtx, smtp.LoginParams{
		Server: smtp.Server{
			Host:     account.SMTPHost,
			Port:     account.SMTPPort,
			Security: account.SMTPSecurity,
		},
		Username: account.Username,
		Password: password,
	})
	if err != nil {
		return loginError(ctx, checkCtx, err, account, account.SMTPHost)
	}

	return nil
}

// loginError turns a failed login to host into what the person sees. A canceled call
// and an unexpected error go up wrapped.
func loginError(ctx, checkCtx context.Context, err error, account domain.Account, host string) error {
	if ctx.Err() != nil {
		return fmt.Errorf("check login to %s: %w", host, err)
	}

	if failure, ok := DescribeLoginError(err, account.Provider(), host); ok {
		switch failure.Kind {
		case LoginFailureRefused:
			return apperr.Invalid(failure.Message)
		case LoginFailureTLS:
			return apperr.FailedPrecondition(failure.Message)
		default:
			return apperr.Unavailable(failure.Message)
		}
	}

	if checkCtx.Err() != nil {
		return apperr.Unavailable(host + " didn't answer in time. Check the server name and port.")
	}

	return fmt.Errorf("check login to %s: %w", host, err)
}

// checkGmailMailboxes checks that Gmail shows All Mail and Trash over IMAP, since sync
// reads mail from those two.
func checkGmailMailboxes(mailboxes []imap.Mailbox) error {
	if problem := GmailMailboxesProblem(mailboxes); problem != "" {
		return apperr.FailedPrecondition(problem)
	}

	return nil
}

// GmailMailboxesProblem says how to show All Mail and Trash over IMAP when Gmail lists
// one of them as hidden, and returns an empty string when both are shown.
func GmailMailboxesProblem(mailboxes []imap.Mailbox) string {
	found := map[domain.MailboxRole]bool{}
	for _, mailbox := range mailboxes {
		if mailbox.Role != nil {
			found[*mailbox.Role] = true
		}
	}

	var hidden []string
	if !found[domain.MailboxRoleAll] {
		hidden = append(hidden, "All Mail")
	}

	if !found[domain.MailboxRoleTrash] {
		hidden = append(hidden, "Trash")
	}

	if len(hidden) == 0 {
		return ""
	}

	return fmt.Sprintf(
		"Gmail does not show %s over IMAP. In Gmail, open Settings, then See all settings, then Labels, and tick Show in IMAP for All Mail and Trash.",
		strings.Join(hidden, " and "),
	)
}
