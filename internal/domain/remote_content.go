package domain

import (
	"strings"
	"time"
)

// TrustedSender is an address, or a domain with its subdomains, whose mail loads remote
// content without asking.
type TrustedSender struct {
	// Sender is a lowercase address such as lena@example.com, or a lowercase domain such
	// as example.com.
	Sender    string
	TrustedAt time.Time
}

// NormalizeTrustedSender returns sender lowercased and trimmed, without the @ in front of
// a domain, and false when it is neither an address nor a domain with a dot.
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

	return sender, true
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
