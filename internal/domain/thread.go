package domain

import "uuid"

// Thread groups the messages of one conversation in an account.
type Thread struct {
	ID        uuid.UUID
	AccountID uuid.UUID
	// GmailThreadID is Gmail's thread ID, nil on other servers.
	GmailThreadID *int64
}
