package domain

// ThreadID identifies a thread.
type ThreadID int64

// Thread groups the messages of one conversation in an account.
type Thread struct {
	ID        ThreadID
	AccountID AccountID
	// GmailThreadID is Gmail's thread ID, nil on other servers.
	GmailThreadID *int64
}
