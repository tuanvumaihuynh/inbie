package autoconfig

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

var testAddress = address{email: "ana@stint.dev", local: "ana", domain: "stint.dev"}

func TestParseConfig(t *testing.T) {
	config := `<?xml version="1.0" encoding="UTF-8"?>
<clientConfig version="1.1">
  <emailProvider id="stint.dev">
    <domain>stint.dev</domain>
    <incomingServer type="pop3">
      <hostname>pop.stint.dev</hostname>
      <port>995</port>
      <socketType>SSL</socketType>
      <username>%EMAILADDRESS%</username>
    </incomingServer>
    <incomingServer type="imap">
      <hostname>imap-plain.stint.dev</hostname>
      <port>143</port>
      <socketType>plain</socketType>
      <username>%EMAILADDRESS%</username>
      <authentication>password-cleartext</authentication>
    </incomingServer>
    <incomingServer type="imap">
      <hostname>imap.%EMAILDOMAIN%</hostname>
      <port>143</port>
      <socketType>STARTTLS</socketType>
      <username>%EMAILLOCALPART%</username>
      <authentication>password-cleartext</authentication>
    </incomingServer>
    <incomingServer type="imap">
      <hostname>oauth.stint.dev</hostname>
      <port>993</port>
      <socketType>SSL</socketType>
      <username>%EMAILADDRESS%</username>
      <authentication>OAuth2</authentication>
    </incomingServer>
    <incomingServer type="imap">
      <hostname>IMAP.Stint.dev</hostname>
      <port>993</port>
      <socketType>SSL</socketType>
      <username>%EMAILLOCALPART%</username>
      <authentication>OAuth2</authentication>
      <authentication>password-cleartext</authentication>
    </incomingServer>
    <outgoingServer type="smtp">
      <hostname>smtp.stint.dev</hostname>
      <port>587</port>
      <socketType>STARTTLS</socketType>
      <username>%EMAILADDRESS%</username>
      <authentication>password-cleartext</authentication>
    </outgoingServer>
  </emailProvider>
</clientConfig>`

	servers, err := parseConfig([]byte(config), testAddress)
	require.NoError(t, err)
	assert.Equal(t, domain.MailServers{
		IMAPHost:     "imap.stint.dev",
		IMAPPort:     993,
		IMAPSecurity: domain.IMAPSecurityTLS,
		SMTPHost:     "smtp.stint.dev",
		SMTPPort:     587,
		SMTPSecurity: domain.SMTPSecuritySTARTTLS,
		Username:     "ana",
	}, servers)
}

func TestParseConfigFallsBackToSTARTTLS(t *testing.T) {
	config := `<clientConfig version="1.1"><emailProvider id="x">
    <incomingServer type="imap">
      <hostname>mail.%EMAILDOMAIN%</hostname><port>143</port><socketType>STARTTLS</socketType>
      <username>%EMAILADDRESS%</username>
    </incomingServer>
    <outgoingServer type="smtp">
      <hostname>mail.%EMAILDOMAIN%</hostname><port>465</port><socketType>SSL</socketType>
    </outgoingServer>
  </emailProvider></clientConfig>`

	servers, err := parseConfig([]byte(config), testAddress)
	require.NoError(t, err)
	assert.Equal(t, domain.MailServers{
		IMAPHost:     "mail.stint.dev",
		IMAPPort:     143,
		IMAPSecurity: domain.IMAPSecuritySTARTTLS,
		SMTPHost:     "mail.stint.dev",
		SMTPPort:     465,
		SMTPSecurity: domain.SMTPSecurityTLS,
		Username:     "ana@stint.dev",
	}, servers)
}

func TestParseConfigRejects(t *testing.T) {
	tests := []struct {
		name   string
		config string
	}{
		{name: "not xml", config: "<html>not found</html"},
		{name: "another root", config: "<html><body>hi</body></html>"},
		{name: "no providers", config: `<clientConfig version="1.1"></clientConfig>`},
		{
			name: "pop only",
			config: `<clientConfig><emailProvider>
				<incomingServer type="pop3"><hostname>pop.stint.dev</hostname><port>995</port><socketType>SSL</socketType></incomingServer>
				<outgoingServer type="smtp"><hostname>smtp.stint.dev</hostname><port>465</port><socketType>SSL</socketType></outgoingServer>
			</emailProvider></clientConfig>`,
		},
		{
			name: "plain only",
			config: `<clientConfig><emailProvider>
				<incomingServer type="imap"><hostname>imap.stint.dev</hostname><port>143</port><socketType>plain</socketType></incomingServer>
				<outgoingServer type="smtp"><hostname>smtp.stint.dev</hostname><port>465</port><socketType>SSL</socketType></outgoingServer>
			</emailProvider></clientConfig>`,
		},
		{
			name: "oauth only",
			config: `<clientConfig><emailProvider>
				<incomingServer type="imap"><hostname>imap.stint.dev</hostname><port>993</port><socketType>SSL</socketType><authentication>OAuth2</authentication></incomingServer>
				<outgoingServer type="smtp"><hostname>smtp.stint.dev</hostname><port>465</port><socketType>SSL</socketType></outgoingServer>
			</emailProvider></clientConfig>`,
		},
		{
			name: "no smtp",
			config: `<clientConfig><emailProvider>
				<incomingServer type="imap"><hostname>imap.stint.dev</hostname><port>993</port><socketType>SSL</socketType></incomingServer>
			</emailProvider></clientConfig>`,
		},
		{
			name: "bad port",
			config: `<clientConfig><emailProvider>
				<incomingServer type="imap"><hostname>imap.stint.dev</hostname><port>99999</port><socketType>SSL</socketType></incomingServer>
				<outgoingServer type="smtp"><hostname>smtp.stint.dev</hostname><port>465</port><socketType>SSL</socketType></outgoingServer>
			</emailProvider></clientConfig>`,
		},
		{
			name: "unknown placeholder in host",
			config: `<clientConfig><emailProvider>
				<incomingServer type="imap"><hostname>%UNKNOWN%.stint.dev</hostname><port>993</port><socketType>SSL</socketType></incomingServer>
				<outgoingServer type="smtp"><hostname>smtp.stint.dev</hostname><port>465</port><socketType>SSL</socketType></outgoingServer>
			</emailProvider></clientConfig>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseConfig([]byte(tt.config), testAddress)
			require.Error(t, err)
		})
	}
}
