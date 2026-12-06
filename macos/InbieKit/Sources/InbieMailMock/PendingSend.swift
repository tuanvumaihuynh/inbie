import InbieMail

/// A message the mock holds back until its send delay has passed.
struct PendingSend {
    var queued: OutboxMessage
    var message: Message
    /// The message this one answers.
    var answeredID: Message.ID?
    var task: Task<Void, Never>?
}
