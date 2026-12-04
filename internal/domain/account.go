package domain

import (
	"time"
	"uuid"
)

// IMAPSecurity is how a connection to an IMAP server is encrypted.
type IMAPSecurity string

// The ways to encrypt an IMAP connection.
const (
	IMAPSecurityTLS      IMAPSecurity = "tls"
	IMAPSecuritySTARTTLS IMAPSecurity = "starttls"
)

// Account is one IMAP login. Its password lives in the Keychain.
type Account struct {
	ID           uuid.UUID
	Email        string
	IMAPHost     string
	IMAPPort     int
	IMAPSecurity IMAPSecurity
	Username     string
	CreatedAt    time.Time
}
