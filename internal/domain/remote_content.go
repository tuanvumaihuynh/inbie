package domain

import (
	"net"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"
)

// TrustedSender is an address, or a domain with its subdomains, whose mail loads remote
// content without asking.
type TrustedSender struct {
	// Sender is a lowercase address such as lena@example.com, or a lowercase domain such
	// as example.com.
	Sender    string
	TrustedAt time.Time
}

// NormalizeTrustedSender returns sender lowercased and trimmed, and a domain as its
// registrable domain without an @ in front, so @mail.example.co.uk is example.co.uk. It
// returns false when sender is neither an address nor a domain with a dot, or is a public
// suffix such as co.uk.
func NormalizeTrustedSender(sender string) (string, bool) {
	sender = strings.ToLower(strings.TrimSpace(sender))
	sender = strings.TrimPrefix(sender, "@")
	if sender == "" || strings.ContainsFunc(sender, isSpaceOrControl) {
		return "", false
	}

	host := sender
	if local, domain, ok := strings.Cut(sender, "@"); ok {
		if local == "" || strings.Contains(domain, "@") {
			return "", false
		}

		host = domain
	}

	if !strings.Contains(host, ".") || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") || strings.Contains(host, "..") {
		return "", false
	}

	if host == sender {
		return registrableDomain(host)
	}

	return sender, true
}

// SenderTrustDomain returns the domain that trusting email's sender as a whole trusts:
// its registrable domain, such as pinterest.com for news@inspire.pinterest.com. It
// returns an empty string when email has no domain that can be trusted.
func SenderTrustDomain(email string) string {
	at := strings.LastIndexByte(email, '@')
	if at < 0 {
		return ""
	}

	d, ok := NormalizeTrustedSender(email[at+1:])
	if !ok {
		return ""
	}

	return d
}

// registrableDomain returns host's registrable domain by the public suffix list, host
// itself when it is an IP address or has none, and false when host is a public suffix.
func registrableDomain(host string) (string, bool) {
	if strings.HasPrefix(host, "[") || net.ParseIP(host) != nil {
		return host, true
	}

	if d, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		return d, true
	}

	if suffix, _ := publicsuffix.PublicSuffix(host); suffix == host {
		return "", false
	}

	return host, true
}

func isSpaceOrControl(r rune) bool {
	return r <= ' ' || r == 0x7f
}

// TrustsSender reports whether trusted holds email, its domain, or a domain above it, so
// trusting example.com covers news.example.com. email is lowercase.
func TrustsSender(trusted map[string]bool, email string) bool {
	if trusted[email] {
		return true
	}

	_, host, ok := strings.Cut(email, "@")
	if !ok {
		return false
	}

	for {
		if trusted[host] {
			return true
		}

		_, parent, ok := strings.Cut(host, ".")
		if !ok || !strings.Contains(parent, ".") {
			return false
		}

		host = parent
	}
}
