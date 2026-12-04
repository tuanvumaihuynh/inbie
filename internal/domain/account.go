package domain

import (
	"strings"
	"time"
)

// AccountID identifies an account. A deleted account's ID is never given to another.
type AccountID int64

// IMAPSecurity is how a connection to an IMAP server is encrypted.
type IMAPSecurity string

// The ways to encrypt an IMAP connection.
const (
	IMAPSecurityTLS      IMAPSecurity = "tls"
	IMAPSecuritySTARTTLS IMAPSecurity = "starttls"
)

// Account is one IMAP login. Its password lives in the Keychain.
type Account struct {
	ID           AccountID
	Email        string
	IMAPHost     string
	IMAPPort     int
	IMAPSecurity IMAPSecurity
	Username     string
	CreatedAt    time.Time
}

// GmailIMAPHost is the IMAP server of every Gmail account.
const GmailIMAPHost = "imap.gmail.com"

// IsGmail reports whether the account logs in to Gmail.
func (a Account) IsGmail() bool {
	return strings.EqualFold(a.IMAPHost, GmailIMAPHost)
}
