package autoconfig_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/autoconfig"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

type fakeHTTP struct {
	pages map[string]string

	mu       sync.Mutex
	requests []string
}

func (f *fakeHTTP) Do(req *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.requests = append(f.requests, req.URL.String())
	f.mu.Unlock()

	if err := req.Context().Err(); err != nil {
		return nil, err
	}

	body, ok := f.pages[req.URL.String()]
	if !ok {
		return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("not found"))}, nil
	}

	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func (f *fakeHTTP) urls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.requests
}

type fakeResolver struct {
	srv map[string][]*net.SRV
	mx  map[string][]*net.MX

	mu      sync.Mutex
	lookups []string
}

func (f *fakeResolver) LookupSRV(ctx context.Context, service, proto, name string) (string, []*net.SRV, error) {
	cname := "_" + service + "._" + proto + "." + name
	f.record(cname)

	if err := ctx.Err(); err != nil {
		return "", nil, err
	}

	records, ok := f.srv[cname]
	if !ok {
		return "", nil, &net.DNSError{Err: "no such host", Name: cname, IsNotFound: true}
	}

	return cname, records, nil
}

func (f *fakeResolver) LookupMX(ctx context.Context, name string) ([]*net.MX, error) {
	f.record("mx " + name)

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	records, ok := f.mx[name]
	if !ok {
		return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
	}

	return records, nil
}

func (f *fakeResolver) record(lookup string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.lookups = append(f.lookups, lookup)
}

func (f *fakeResolver) calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.lookups
}

func configFile(imapHost, smtpHost string) string {
	return `<clientConfig version="1.1"><emailProvider id="x">
  <incomingServer type="imap">
    <hostname>` + imapHost + `</hostname><port>993</port><socketType>SSL</socketType>
    <username>%EMAILADDRESS%</username><authentication>password-cleartext</authentication>
  </incomingServer>
  <outgoingServer type="smtp">
    <hostname>` + smtpHost + `</hostname><port>465</port><socketType>SSL</socketType>
    <username>%EMAILADDRESS%</username><authentication>password-cleartext</authentication>
  </outgoingServer>
</emailProvider></clientConfig>`
}

const (
	domainConfigURL    = "https://autoconfig.stint.dev/mail/config-v1.1.xml?emailaddress=ana%40stint.dev"
	wellKnownConfigURL = "https://stint.dev/.well-known/autoconfig/mail/config-v1.1.xml"
	ispdbStintURL      = "https://autoconfig.thunderbird.net/v1.1/stint.dev"
)

func tlsServers(imapHost, smtpHost string, source domain.ServerSource) domain.MailServers {
	return domain.MailServers{
		IMAPHost:     imapHost,
		IMAPPort:     993,
		IMAPSecurity: domain.IMAPSecurityTLS,
		SMTPHost:     smtpHost,
		SMTPPort:     465,
		SMTPSecurity: domain.SMTPSecurityTLS,
		Username:     "ana@stint.dev",
		Provider:     domain.ProviderOther,
		Source:       source,
	}
}

func TestFindPresets(t *testing.T) {
	tests := []struct {
		email string
		want  domain.MailServers
	}{
		{
			email: "ana@gmail.com",
			want: domain.MailServers{
				IMAPHost: "imap.gmail.com", IMAPPort: 993, IMAPSecurity: domain.IMAPSecurityTLS,
				SMTPHost: "smtp.gmail.com", SMTPPort: 465, SMTPSecurity: domain.SMTPSecurityTLS,
				Username: "ana@gmail.com", Provider: domain.ProviderGmail, Source: domain.ServerSourcePreset,
			},
		},
		{
			email: "ana@GoogleMail.com",
			want: domain.MailServers{
				IMAPHost: "imap.gmail.com", IMAPPort: 993, IMAPSecurity: domain.IMAPSecurityTLS,
				SMTPHost: "smtp.gmail.com", SMTPPort: 465, SMTPSecurity: domain.SMTPSecurityTLS,
				Username: "ana@GoogleMail.com", Provider: domain.ProviderGmail, Source: domain.ServerSourcePreset,
			},
		},
		{
			email: "ana@me.com",
			want: domain.MailServers{
				IMAPHost: "imap.mail.me.com", IMAPPort: 993, IMAPSecurity: domain.IMAPSecurityTLS,
				SMTPHost: "smtp.mail.me.com", SMTPPort: 587, SMTPSecurity: domain.SMTPSecuritySTARTTLS,
				Username: "ana@me.com", Provider: domain.ProviderICloud, Source: domain.ServerSourcePreset,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.email, func(t *testing.T) {
			client := &fakeHTTP{}
			resolver := &fakeResolver{}

			servers, err := autoconfig.New(client, resolver).FindServers(t.Context(), tt.email)
			require.NoError(t, err)
			assert.Equal(t, tt.want, servers)
			assert.Empty(t, client.urls(), "a preset needs no network")
			assert.Empty(t, resolver.calls(), "a preset needs no network")
		})
	}
}

func TestFindMicrosoftConsumerDomains(t *testing.T) {
	for _, email := range []string{"ana@outlook.com", "ana@hotmail.com", "ana@hotmail.co.uk", "ana@live.fr", "ana@msn.com"} {
		t.Run(email, func(t *testing.T) {
			client := &fakeHTTP{}
			resolver := &fakeResolver{}

			_, err := autoconfig.New(client, resolver).FindServers(t.Context(), email)
			require.ErrorIs(t, err, autoconfig.ErrMicrosoftOAuth)
			assert.Empty(t, client.urls())
			assert.Empty(t, resolver.calls())
		})
	}
}

func TestFindDomainConfig(t *testing.T) {
	client := &fakeHTTP{pages: map[string]string{
		domainConfigURL: configFile("imap.stint.dev", "smtp.stint.dev"),
		ispdbStintURL:   configFile("imap.ispdb.dev", "smtp.ispdb.dev"),
	}}

	servers, err := autoconfig.New(client, &fakeResolver{}).FindServers(t.Context(), "ana@stint.dev")
	require.NoError(t, err)
	assert.Equal(t, tlsServers("imap.stint.dev", "smtp.stint.dev", domain.ServerSourceAutoconfig), servers)
}

func TestFindWellKnownConfig(t *testing.T) {
	client := &fakeHTTP{pages: map[string]string{
		wellKnownConfigURL: configFile("imap.stint.dev", "smtp.stint.dev"),
		ispdbStintURL:      configFile("imap.ispdb.dev", "smtp.ispdb.dev"),
	}}

	servers, err := autoconfig.New(client, &fakeResolver{}).FindServers(t.Context(), "ana@stint.dev")
	require.NoError(t, err)
	assert.Equal(t, tlsServers("imap.stint.dev", "smtp.stint.dev", domain.ServerSourceAutoconfig), servers)
	assert.Contains(t, client.urls(), domainConfigURL, "the autoconfig host is asked first")
}

func TestFindISPDB(t *testing.T) {
	client := &fakeHTTP{pages: map[string]string{
		ispdbStintURL: configFile("imap.ispdb.dev", "smtp.ispdb.dev"),
	}}
	resolver := &fakeResolver{srv: map[string][]*net.SRV{
		"_imaps._tcp.stint.dev":       {{Target: "imap.srv.dev.", Port: 993}},
		"_submissions._tcp.stint.dev": {{Target: "smtp.srv.dev.", Port: 465}},
	}}

	servers, err := autoconfig.New(client, resolver).FindServers(t.Context(), "ana@stint.dev")
	require.NoError(t, err)
	assert.Equal(t, tlsServers("imap.ispdb.dev", "smtp.ispdb.dev", domain.ServerSourceISPDB), servers)
}

func TestFindSRV(t *testing.T) {
	resolver := &fakeResolver{srv: map[string][]*net.SRV{
		"_imaps._tcp.stint.dev":      {{Target: ".", Port: 0}},
		"_imap._tcp.stint.dev":       {{Target: "Mail.Stint.dev.", Port: 143}},
		"_submission._tcp.stint.dev": {{Target: "mail.stint.dev.", Port: 587}},
	}}

	servers, err := autoconfig.New(&fakeHTTP{}, resolver).FindServers(t.Context(), "ana@stint.dev")
	require.NoError(t, err)
	assert.Equal(t, domain.MailServers{
		IMAPHost:     "mail.stint.dev",
		IMAPPort:     143,
		IMAPSecurity: domain.IMAPSecuritySTARTTLS,
		SMTPHost:     "mail.stint.dev",
		SMTPPort:     587,
		SMTPSecurity: domain.SMTPSecuritySTARTTLS,
		Username:     "ana@stint.dev",
		Provider:     domain.ProviderOther,
		Source:       domain.ServerSourceSRV,
	}, servers)
}

func TestFindSRVSkipsTargetsOutsideTheDomain(t *testing.T) {
	resolver := &fakeResolver{srv: map[string][]*net.SRV{
		"_imaps._tcp.stint.dev":       {{Target: "imap.attacker.dev.", Port: 993}},
		"_submissions._tcp.stint.dev": {{Target: "smtp.attacker.dev.", Port: 465}},
	}}

	_, err := autoconfig.New(&fakeHTTP{}, resolver).FindServers(t.Context(), "ana@stint.dev")
	require.ErrorIs(t, err, autoconfig.ErrNotFound)
}

func TestFindAddressWithUnsearchableDomain(t *testing.T) {
	_, err := autoconfig.New(&fakeHTTP{}, &fakeResolver{}).FindServers(t.Context(), "ana@localhost")
	require.ErrorIs(t, err, autoconfig.ErrNotFound)
}

func TestHTTPSOnlyRedirect(t *testing.T) {
	via := []*http.Request{{}}

	httpsReq, err := http.NewRequest(http.MethodGet, "https://autoconfig.stint.dev/", nil)
	require.NoError(t, err)
	require.NoError(t, autoconfig.HTTPSOnlyRedirect(httpsReq, via))

	httpReq, err := http.NewRequest(http.MethodGet, "http://autoconfig.stint.dev/", nil)
	require.NoError(t, err)
	require.Error(t, autoconfig.HTTPSOnlyRedirect(httpReq, via))
}

func TestFindSRVNeedsSubmission(t *testing.T) {
	resolver := &fakeResolver{srv: map[string][]*net.SRV{
		"_imaps._tcp.stint.dev": {{Target: "mail.stint.dev.", Port: 993}},
	}}

	_, err := autoconfig.New(&fakeHTTP{}, resolver).FindServers(t.Context(), "ana@stint.dev")
	require.ErrorIs(t, err, autoconfig.ErrNotFound)
}

func TestFindGoogleWorkspace(t *testing.T) {
	resolver := &fakeResolver{mx: map[string][]*net.MX{
		"stint.dev": {{Host: "aspmx.l.google.com.", Pref: 1}, {Host: "alt1.aspmx.l.google.com.", Pref: 5}},
	}}

	servers, err := autoconfig.New(&fakeHTTP{}, resolver).FindServers(t.Context(), "ana@stint.dev")
	require.NoError(t, err)
	assert.Equal(t, domain.MailServers{
		IMAPHost:     "imap.gmail.com",
		IMAPPort:     993,
		IMAPSecurity: domain.IMAPSecurityTLS,
		SMTPHost:     "smtp.gmail.com",
		SMTPPort:     465,
		SMTPSecurity: domain.SMTPSecurityTLS,
		Username:     "ana@stint.dev",
		Provider:     domain.ProviderGmail,
		Source:       domain.ServerSourceMX,
	}, servers)
}

func TestFindICloudCustomDomain(t *testing.T) {
	resolver := &fakeResolver{mx: map[string][]*net.MX{
		"stint.dev": {{Host: "mx01.mail.icloud.com.", Pref: 10}},
	}}

	servers, err := autoconfig.New(&fakeHTTP{}, resolver).FindServers(t.Context(), "ana@stint.dev")
	require.NoError(t, err)
	assert.Equal(t, "imap.mail.me.com", servers.IMAPHost)
	assert.Equal(t, "ana@stint.dev", servers.Username)
	assert.Equal(t, domain.ProviderICloud, servers.Provider)
	assert.Equal(t, domain.ServerSourceMX, servers.Source)
}

func TestFindMXProvider(t *testing.T) {
	client := &fakeHTTP{pages: map[string]string{
		"https://autoconfig.thunderbird.net/v1.1/hostmail.net": configFile("imap.hostmail.net", "smtp.hostmail.net"),
	}}
	resolver := &fakeResolver{mx: map[string][]*net.MX{
		"stint.dev": {{Host: "mx1.eu.hostmail.net.", Pref: 10}},
	}}

	servers, err := autoconfig.New(client, resolver).FindServers(t.Context(), "ana@stint.dev")
	require.NoError(t, err)
	assert.Equal(t, tlsServers("imap.hostmail.net", "smtp.hostmail.net", domain.ServerSourceMX), servers)
}

func TestFindMicrosoftHosted(t *testing.T) {
	t.Run("mx", func(t *testing.T) {
		resolver := &fakeResolver{mx: map[string][]*net.MX{
			"stint.dev": {{Host: "stint-dev.mail.protection.outlook.com.", Pref: 0}},
		}}

		_, err := autoconfig.New(&fakeHTTP{}, resolver).FindServers(t.Context(), "ana@stint.dev")
		require.ErrorIs(t, err, autoconfig.ErrMicrosoftOAuth)
	})

	t.Run("config", func(t *testing.T) {
		client := &fakeHTTP{pages: map[string]string{
			ispdbStintURL: configFile("outlook.office365.com", "smtp.office365.com"),
		}}

		_, err := autoconfig.New(client, &fakeResolver{}).FindServers(t.Context(), "ana@stint.dev")
		require.ErrorIs(t, err, autoconfig.ErrMicrosoftOAuth)
	})
}

func TestFindNothing(t *testing.T) {
	client := &fakeHTTP{}
	resolver := &fakeResolver{}

	_, err := autoconfig.New(client, resolver).FindServers(t.Context(), "ana@stint.dev")
	require.ErrorIs(t, err, autoconfig.ErrNotFound)
	assert.ElementsMatch(t, []string{domainConfigURL, wellKnownConfigURL, ispdbStintURL}, client.urls())
	assert.ElementsMatch(t, []string{
		"_imaps._tcp.stint.dev",
		"_imap._tcp.stint.dev",
		"mx stint.dev",
	}, resolver.calls())
}

func TestFindCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := autoconfig.New(&fakeHTTP{}, &fakeResolver{}).FindServers(ctx, "ana@stint.dev")
	require.ErrorIs(t, err, context.Canceled)
	assert.False(t, errors.Is(err, autoconfig.ErrNotFound))
}

func TestFindRejectsBadAddress(t *testing.T) {
	for _, email := range []string{"ana", "Ana <ana@stint.dev>", "ana@stint", "ana@-stint.dev", "ana@stint.dev/x"} {
		t.Run(email, func(t *testing.T) {
			client := &fakeHTTP{}

			_, err := autoconfig.New(client, &fakeResolver{}).FindServers(t.Context(), email)
			require.Error(t, err)
			assert.Empty(t, client.urls())
		})
	}
}
