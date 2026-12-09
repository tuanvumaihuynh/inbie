package domain

// Arrival is a message that came into an inbox while Inbie was running, unread, so
// the app can tell the person about it. Mail the first sync of a mailbox finds is not
// an arrival.
type Arrival struct {
	AccountID AccountID
	ThreadID  ThreadID
	Subject   string
	// From is the first sender, with Kind AddressKindFrom; empty when the mail has none.
	From Address
	// DeliveredTo is the address the mail was received at, lowercased; empty when the
	// headers do not say.
	DeliveredTo string
}
