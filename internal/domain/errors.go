package domain

import "errors"

// The outcomes the account store reports.
var (
	ErrAccountNotFound = errors.New("account not found")
	ErrAccountExists   = errors.New("account with this email already exists")
)

// The outcomes the mailbox store reports.
var (
	ErrMailboxNotFound = errors.New("mailbox not found")
	ErrMailboxExists   = errors.New("mailbox with this path already exists")
)

// The outcomes the message store reports.
var (
	ErrThreadNotFound        = errors.New("thread not found")
	ErrThreadExists          = errors.New("thread with this gmail id already exists")
	ErrMessageNotFound       = errors.New("message not found")
	ErrMessageExists         = errors.New("message with this gmail id already exists")
	ErrMessageIDsTaken       = errors.New("every message id of this receive second is taken")
	ErrMessageTimeOutOfRange = errors.New("receive time is outside the times a message id can hold")
	ErrMessageBodyNotFound   = errors.New("message body not found")
	ErrLocationNotFound      = errors.New("no message at this mailbox and uid")
	ErrLocationExists        = errors.New("mailbox and uid already hold a message")
	ErrNoTrashMailbox        = errors.New("the account has no trash mailbox")
	ErrNoMailReceivedAt      = errors.New("no mail was received at this address")
	ErrNoJunkMailbox         = errors.New("the account has no junk mailbox")
	ErrNoInboxMailbox        = errors.New("the account has no inbox")
	ErrMailboxOfOtherAccount = errors.New("the mailbox belongs to another account")
	ErrAttachmentNotFound    = errors.New("attachment not found")
)

// The outcomes of fetching an attachment from the server.
var (
	ErrAttachmentNotOnServer = errors.New("no mailbox on the server holds the message yet")
)

// The outcomes the outbox store reports.
var (
	ErrOutboxMessageNotFound = errors.New("outbox message not found")
	ErrOutboxMessageSending  = errors.New("outbox message is being sent")
)

// The outcomes the remote content store reports.
var (
	ErrTrustedSenderNotFound = errors.New("trusted sender not found")
)

// The outcomes the draft store reports.
var (
	ErrDraftNotFound = errors.New("draft not found")
)
