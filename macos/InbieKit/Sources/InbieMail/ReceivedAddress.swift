import Foundation

/// An address mail was received at, for the routes of a Space.
public struct ReceivedAddress: Sendable, Hashable, Identifiable {
    public var email: String
    public var messageCount: Int
    public var lastReceivedAt: Date?
    /// The Space that holds the mail received at the address; nil when none does.
    public var spaceID: Space.ID?

    public var id: String {
        email
    }

    public init(email: String, messageCount: Int, lastReceivedAt: Date? = nil, spaceID: Space.ID? = nil) {
        self.email = email
        self.messageCount = messageCount
        self.lastReceivedAt = lastReceivedAt
        self.spaceID = spaceID
    }
}
