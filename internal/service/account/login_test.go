package account

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
	"github.com/tuanvumaihuynh/inbie/internal/smtp"
)

func TestDescribeLoginError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		provider domain.Provider
		want     LoginFailure
		ok       bool
	}{
		{
			name:     "gmail refused",
			err:      fmt.Errorf("login: %w", &imap.LoginError{Text: "[AUTHENTICATIONFAILED] Invalid credentials (Failure)"}),
			provider: domain.ProviderGmail,
			want:     LoginFailure{Kind: LoginFailureRefused, Message: "Google refused the password. Use an App Password, not your Google password."},
			ok:       true,
		},
		{
			name:     "icloud refused",
			err:      &smtp.LoginError{Text: "535 5.7.8 Authentication failed"},
			provider: domain.ProviderICloud,
			want:     LoginFailure{Kind: LoginFailureRefused, Message: "Apple refused the password. Use an app-specific password, not your Apple Account password."},
			ok:       true,
		},
		{
			name:     "other refused",
			err:      &imap.LoginError{Text: "NO [AUTHENTICATIONFAILED] Authentication failed."},
			provider: domain.ProviderOther,
			want:     LoginFailure{Kind: LoginFailureRefused, Message: "The mail server refused the username or password."},
			ok:       true,
		},
		{
			name:     "unreachable",
			err:      fmt.Errorf("%w mail.stint.dev:993: dial tcp: lookup mail.stint.dev: no such host", imap.ErrConnect),
			provider: domain.ProviderOther,
			want:     LoginFailure{Kind: LoginFailureUnreachable, Message: "Inbie can't reach mail.stint.dev. Check your internet connection and the server name."},
			ok:       true,
		},
		{
			name:     "smtp unreachable",
			err:      fmt.Errorf("%w mail.stint.dev:465: i/o timeout", smtp.ErrConnect),
			provider: domain.ProviderOther,
			want:     LoginFailure{Kind: LoginFailureUnreachable, Message: "Inbie can't reach mail.stint.dev. Check your internet connection and the server name."},
			ok:       true,
		},
		{
			name: "untrusted certificate",
			err: fmt.Errorf("%w mail.stint.dev:993: %w", imap.ErrConnect,
				&tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}}),
			provider: domain.ProviderOther,
			want:     LoginFailure{Kind: LoginFailureTLS, Message: "Inbie couldn't make a secure connection to mail.stint.dev. Check the server name and port."},
			ok:       true,
		},
		{
			name:     "wrong name on certificate",
			err:      fmt.Errorf("%w mail.stint.dev:993: start tls: %w", imap.ErrConnect, x509.HostnameError{Host: "mail.stint.dev"}),
			provider: domain.ProviderOther,
			want:     LoginFailure{Kind: LoginFailureTLS, Message: "Inbie couldn't make a secure connection to mail.stint.dev. Check the server name and port."},
			ok:       true,
		},
		{
			name:     "not tls",
			err:      fmt.Errorf("%w mail.stint.dev:143: %w", imap.ErrConnect, tls.RecordHeaderError{Msg: "first record does not look like a TLS handshake"}),
			provider: domain.ProviderOther,
			want:     LoginFailure{Kind: LoginFailureTLS, Message: "Inbie couldn't make a secure connection to mail.stint.dev. Check the server name and port."},
			ok:       true,
		},
		{
			name:     "unexpected",
			err:      errors.New("list mailboxes: imap: BAD unexpected"),
			provider: domain.ProviderOther,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := DescribeLoginError(tt.err, tt.provider, "mail.stint.dev")
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestAddAccountLoginFailures(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		kind    apperr.Kind
		message string
	}{
		{
			name:    "refused",
			err:     &imap.LoginError{Text: "Authentication failed."},
			kind:    apperr.KindInvalid,
			message: "The mail server refused the username or password.",
		},
		{
			name:    "tls",
			err:     fmt.Errorf("%w mail.stint.dev:993: %w", imap.ErrConnect, x509.UnknownAuthorityError{}),
			kind:    apperr.KindFailedPrecondition,
			message: "Inbie couldn't make a secure connection to mail.stint.dev. Check the server name and port.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			f.dialer.err = tt.err

			_, err := f.service.AddAccount(t.Context(), AddAccountParams{
				Email:        "ana@stint.dev",
				IMAPHost:     "mail.stint.dev",
				IMAPPort:     993,
				IMAPSecurity: domain.IMAPSecurityTLS,
				SMTPHost:     "mail.stint.dev",
				SMTPPort:     465,
				SMTPSecurity: domain.SMTPSecurityTLS,
				Password:     "s3cret",
			})
			assertAppErr(t, err, tt.kind, tt.message)
			require.Empty(t, f.store.accounts)
		})
	}
}

func TestAddAccountServerDoesNotAnswer(t *testing.T) {
	f := newFixture()
	f.dialer.hang = true
	f.service.loginTimeout = 10 * time.Millisecond

	_, err := f.service.AddAccount(t.Context(), AddAccountParams{Email: "ana@gmail.com", Password: "app-password"})
	assertAppErr(t, err, apperr.KindUnavailable, "imap.gmail.com didn't answer in time. Check the server name and port.")
}
