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
	// Signature is plain text the app puts below a new message's body.
	Signature string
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

// The servers of every iCloud account.
const (
	ICloudIMAPHost = "imap.mail.me.com"
	ICloudSMTPHost = "smtp.mail.me.com"
)

// Provider is who runs an account's mail servers, where that changes what the person
// must do to sign in, such as making an app password.
type Provider string

// The providers Inbie knows.
const (
	ProviderGmail  Provider = "gmail"
	ProviderICloud Provider = "icloud"
	ProviderOther  Provider = "other"
)

// ProviderOfIMAPHost is the provider of an IMAP server.
func ProviderOfIMAPHost(host string) Provider {
	switch {
	case strings.EqualFold(host, GmailIMAPHost):
		return ProviderGmail
	case strings.EqualFold(host, ICloudIMAPHost):
		return ProviderICloud
	default:
		return ProviderOther
	}
}

// Provider is who runs the account's mail servers.
func (a Account) Provider() Provider {
	return ProviderOfIMAPHost(a.IMAPHost)
}

// ServerSource is where the servers of an address were found.
type ServerSource string

// The places servers are found, in the order they are tried.
const (
	ServerSourcePreset     ServerSource = "preset"
	ServerSourceAutoconfig ServerSource = "autoconfig"
	ServerSourceISPDB      ServerSource = "ispdb"
	ServerSourceSRV        ServerSource = "srv"
	ServerSourceMX         ServerSource = "mx"
)

// MailServers are the IMAP and SMTP servers of an address, and the username that signs
// in to both.
type MailServers struct {
	IMAPHost     string
	IMAPPort     int
	IMAPSecurity IMAPSecurity
	SMTPHost     string
	SMTPPort     int
	SMTPSecurity SMTPSecurity
	Username     string
	Provider     Provider
	Source       ServerSource
}

// SyncState is how an account's sync goes.
type SyncState string

// The states of an account's sync.
const (
	// SyncStateSyncing is a sync that connects or catches up with the server.
	SyncStateSyncing SyncState = "syncing"
	// SyncStateOK is a sync that is up to date and waits for new mail.
	SyncStateOK SyncState = "ok"
	// SyncStateAuthFailed is a sync the server or the keychain refused the password of, or
	// that has none. It waits for the person to sign in again.
	SyncStateAuthFailed SyncState = "auth_failed"
	// SyncStateConnectionError is a sync that failed to reach or talk to the server, and
	// tries again.
	SyncStateConnectionError SyncState = "connection_error"
	// SyncStatePaused is a sync stopped until the person changes a setting on the server.
	SyncStatePaused SyncState = "paused"
)

// AccountStatus is how an account's sync goes. Message says what went wrong in plain
// words, and is empty while the sync goes well.
type AccountStatus struct {
	AccountID AccountID
	State     SyncState
	Message   string
}
