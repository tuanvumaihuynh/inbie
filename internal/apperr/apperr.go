package apperr

// Kind is a semantic failure category. The zero value is KindInternal, so an Error
// built without a Kind is an internal failure.
type Kind int

const (
	// KindInternal is an unexpected failure. It is the zero value.
	KindInternal Kind = iota
	// KindInvalid is a malformed or rejected request.
	KindInvalid
	// KindNotFound is a missing resource.
	KindNotFound
	// KindConflict is a clash with existing state.
	KindConflict
	// KindFailedPrecondition is a request that the current state does not allow.
	KindFailedPrecondition
	// KindUnavailable is a transient failure that the caller may retry.
	KindUnavailable
)

// Error is the structured error a service returns. Message is the text for people.
type Error struct {
	Kind    Kind
	Message string
}

// Error returns the message. A nil Error has an empty message.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}

	return e.Message
}

func newError(kind Kind, message string) *Error {
	return &Error{Kind: kind, Message: message}
}

// Internal is an unexpected failure whose message the client may still see.
func Internal(message string) *Error {
	return newError(KindInternal, message)
}

// Invalid is a malformed or rejected request.
func Invalid(message string) *Error {
	return newError(KindInvalid, message)
}

// NotFound is a missing resource.
func NotFound(message string) *Error {
	return newError(KindNotFound, message)
}

// Conflict is a clash with existing state.
func Conflict(message string) *Error {
	return newError(KindConflict, message)
}

// FailedPrecondition is a request that the current state does not allow.
func FailedPrecondition(message string) *Error {
	return newError(KindFailedPrecondition, message)
}

// Unavailable is a transient failure that the caller may retry.
func Unavailable(message string) *Error {
	return newError(KindUnavailable, message)
}
