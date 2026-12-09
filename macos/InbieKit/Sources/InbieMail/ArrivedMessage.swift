import Foundation

/// Unread mail that came into an inbox while the app could hear of it, to tell the
/// person about. Mail an account's first sync finds does not arrive.
public struct ArrivedMessage: Sendable, Hashable {
    public var accountID: Account.ID
    public var threadID: MailThread.ID
    public var subject: String
    /// The sender; its email is empty when the mail names none.
    public var sender: Address
    /// The address the mail was received at, lowercased; empty when the headers do not say.
    public var deliveredTo: String

    public init(accountID: Account.ID, threadID: MailThread.ID, subject: String, sender: Address, deliveredTo: String) {
        self.accountID = accountID
        self.threadID = threadID
        self.subject = subject
        self.sender = sender
        self.deliveredTo = deliveredTo
    }
}
