package autoconfig

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// clientConfig is a mail config file in the config-v1.1 format.
type clientConfig struct {
	XMLName   xml.Name        `xml:"clientConfig"`
	Providers []emailProvider `xml:"emailProvider"`
}

type emailProvider struct {
	Incoming []serverConfig `xml:"incomingServer"`
	Outgoing []serverConfig `xml:"outgoingServer"`
}

type serverConfig struct {
	Type           string   `xml:"type,attr"`
	Hostname       string   `xml:"hostname"`
	Port           string   `xml:"port"`
	SocketType     string   `xml:"socketType"`
	Username       string   `xml:"username"`
	Authentication []string `xml:"authentication"`
}

// passwordAuth are the authentication methods that sign in with a password.
var passwordAuth = map[string]bool{
	"password-cleartext": true,
	"plain":              true,
	"password-encrypted": true,
	"secure":             true,
}

// parseConfig reads a config file and picks its IMAP and SMTP servers: over TLS when the
// file lists one, else STARTTLS, never in the clear, and only those that take a
// password.
func parseConfig(data []byte, addr address) (domain.MailServers, error) {
	var config clientConfig
	if err := xml.Unmarshal(data, &config); err != nil {
		return domain.MailServers{}, fmt.Errorf("unmarshal: %w", err)
	}

	for _, provider := range config.Providers {
		incoming, imapTLS, ok := pickServer(provider.Incoming, "imap", addr)
		if !ok {
			continue
		}

		outgoing, smtpTLS, ok := pickServer(provider.Outgoing, "smtp", addr)
		if !ok {
			continue
		}

		port, _ := strconv.Atoi(strings.TrimSpace(incoming.Port))
		smtpPort, _ := strconv.Atoi(strings.TrimSpace(outgoing.Port))
		servers := domain.MailServers{
			IMAPHost:     incoming.Hostname,
			IMAPPort:     port,
			IMAPSecurity: domain.IMAPSecuritySTARTTLS,
			SMTPHost:     outgoing.Hostname,
			SMTPPort:     smtpPort,
			SMTPSecurity: domain.SMTPSecuritySTARTTLS,
			Username:     incoming.Username,
		}
		if imapTLS {
			servers.IMAPSecurity = domain.IMAPSecurityTLS
		}

		if smtpTLS {
			servers.SMTPSecurity = domain.SMTPSecurityTLS
		}

		if servers.Username == "" {
			servers.Username = addr.email
		}

		return servers, nil
	}

	return domain.MailServers{}, fmt.Errorf("%w: no IMAP and SMTP servers that take a password over TLS", errNoConfig)
}

// pickServer returns the first usable server of kind over TLS, else the first over
// STARTTLS, with its placeholders filled in, and reports whether it is over TLS.
func pickServer(servers []serverConfig, kind string, addr address) (serverConfig, bool, bool) {
	var startTLS *serverConfig
	for _, s := range servers {
		if !strings.EqualFold(s.Type, kind) || !usable(s) {
			continue
		}

		s.Hostname = strings.ToLower(strings.TrimSpace(fillPlaceholders(s.Hostname, addr)))
		s.Username = strings.TrimSpace(fillPlaceholders(s.Username, addr))
		if s.Hostname == "" || strings.ContainsAny(s.Hostname, " /%") {
			continue
		}

		switch strings.ToUpper(strings.TrimSpace(s.SocketType)) {
		case "SSL":
			return s, true, true
		case "STARTTLS":
			if startTLS == nil {
				startTLS = &s
			}
		}
	}

	if startTLS != nil {
		return *startTLS, false, true
	}

	return serverConfig{}, false, false
}

func usable(s serverConfig) bool {
	port, err := strconv.Atoi(strings.TrimSpace(s.Port))
	if err != nil || port < 1 || port > 65535 {
		return false
	}

	if len(s.Authentication) == 0 {
		return true
	}

	for _, auth := range s.Authentication {
		if passwordAuth[strings.ToLower(strings.TrimSpace(auth))] {
			return true
		}
	}

	return false
}

// fillPlaceholders puts the address's parts in place of the file's placeholders.
func fillPlaceholders(s string, addr address) string {
	return strings.NewReplacer(
		"%EMAILADDRESS%", addr.email,
		"%EMAILLOCALPART%", addr.local,
		"%EMAILDOMAIN%", addr.domain,
	).Replace(s)
}
