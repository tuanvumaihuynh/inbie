package account

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/autoconfig"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

func TestDiscoverServers(t *testing.T) {
	f := newFixture()

	servers, err := f.service.DiscoverServers(t.Context(), " ana@gmail.com ")
	require.NoError(t, err)

	want := gmailServers
	want.Username = "ana@gmail.com"
	assert.Equal(t, want, servers)
	assert.Equal(t, []string{"ana@gmail.com"}, f.finder.got)
}

func TestDiscoverServersFails(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		kind    apperr.Kind
		message string
	}{
		{
			name:    "not found",
			err:     fmt.Errorf("find: %w", autoconfig.ErrNotFound),
			kind:    apperr.KindNotFound,
			message: "Inbie couldn't find the mail servers for stint.dev. Enter them yourself.",
		},
		{
			name:    "microsoft",
			err:     autoconfig.ErrMicrosoftOAuth,
			kind:    apperr.KindFailedPrecondition,
			message: "This account needs Sign in with Microsoft, which Inbie doesn't support yet.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			f.finder.err = tt.err

			_, err := f.service.DiscoverServers(t.Context(), "ana@stint.dev")
			assertAppErr(t, err, tt.kind, tt.message)
		})
	}
}

func TestDiscoverServersCanceled(t *testing.T) {
	f := newFixture()
	f.finder.err = fmt.Errorf("find servers: %w", context.Canceled)

	_, err := f.service.DiscoverServers(t.Context(), "ana@stint.dev")
	require.ErrorIs(t, err, context.Canceled)
	_, ok := errors.AsType[*apperr.Error](err)
	assert.False(t, ok)
}

func TestDiscoverServersRejectsBadEmail(t *testing.T) {
	f := newFixture()

	_, err := f.service.DiscoverServers(t.Context(), "ana")
	assertAppErr(t, err, apperr.KindInvalid, `email "ana" is not an email address`)

	_, err = f.service.DiscoverServers(t.Context(), "")
	assertAppErr(t, err, apperr.KindInvalid, "email is required")
	assert.Empty(t, f.finder.got)
}

func TestDiscoverServersFindsICloud(t *testing.T) {
	f := newFixture()
	f.finder.servers = domain.MailServers{IMAPHost: "imap.mail.me.com", Provider: domain.ProviderICloud}

	servers, err := f.service.DiscoverServers(t.Context(), "ana@icloud.com")
	require.NoError(t, err)
	assert.Equal(t, domain.ProviderICloud, servers.Provider)
}
