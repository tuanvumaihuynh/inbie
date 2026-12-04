import InbieMail

/// One reversible change to a thread.
struct MailEdit: Sendable {
    typealias Revert = @Sendable (any MailStore) async throws -> Void

    var actionName: String
    var message: String
    var threadID: MailThread.ID
    /// Returns how to take the change back, or nil when it changed nothing.
    var apply: @Sendable (any MailStore) async throws -> Revert?
}
