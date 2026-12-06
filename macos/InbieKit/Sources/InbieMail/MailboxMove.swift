import Foundation

public struct MailboxMove: Sendable, Hashable, Identifiable {
    /// Opaque: lets a store find what it needs to take the move back.
    public var id: String
    public var previousMailboxes: [Message.ID: MailboxRole]

    public init(id: String = UUID().uuidString, previousMailboxes: [Message.ID: MailboxRole]) {
        self.id = id
        self.previousMailboxes = previousMailboxes
    }
}
