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

// SMTPSecurity is how a connection to an SMTP server is encrypted.
type SMTPSecurity string

// The ways to encrypt an SMTP connection.
const (
	SMTPSecurityTLS      SMTPSecurity = "tls"
	SMTPSecuritySTARTTLS SMTPSecurity = "starttls"
)

// Account is one IMAP login, and the SMTP server that sends its mail with the same
// username and password. Its password lives in the Keychain. SMTPHost is empty for an
// account added before Inbie could send.
type Account struct {
	ID           AccountID
	Email        string
	IMAPHost     string
	IMAPPort     int
	IMAPSecurity IMAPSecurity
	Username     string
	CreatedAt    time.Time
	SMTPHost     string
	SMTPPort     int
	SMTPSecurity SMTPSecurity
}

// The servers of every Gmail account.
const (
	GmailIMAPHost = "imap.gmail.com"
	GmailSMTPHost = "smtp.gmail.com"
)

// IsGmail reports whether the account logs in to Gmail.
func (a Account) IsGmail() bool {
	return strings.EqualFold(a.IMAPHost, GmailIMAPHost)
}
