package domain

import "time"

// OutboxID identifies a message in the outbox.
type OutboxID int64

// OutboxMessage is a message waiting to leave. It waits for the send delay, so it can be
// taken back, and stays after an error until it leaves or is taken back.
type OutboxMessage struct {
	ID        OutboxID
	AccountID AccountID
	// From is the account's address.
	From string
	// To are the addresses in the To header, as the outbox shows them.
	To      []Address
	Subject string
	// Recipients are every address the message goes to, Bcc included.
	Recipients []string
	// Raw is the whole message, without a Bcc header.
	Raw []byte
	// Answers is the message a reply answers, marked answered once the reply leaves;
	// nil for other mail.
	Answers *MessageID
	// SendAt is when the message leaves, or is tried again after an error.
	SendAt time.Time
	// SendingAt is set while the message is being sent, nil otherwise.
	SendingAt *time.Time
	// Error says why the last try failed, empty before it.
	Error string
	// Failed is set when the server refused the message for good, so it is not tried
	// again.
	Failed bool
}

// OutboxFailure is a send that failed: why, and whether the message is tried again at
// RetryAt or, refused for good, never.
type OutboxFailure struct {
	ID      OutboxID
	Error   string
	Failed  bool
	RetryAt time.Time
}
