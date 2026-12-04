public struct MailboxMove: Sendable, Hashable {
    public var previousMailboxes: [Message.ID: MailboxRole]

    public init(previousMailboxes: [Message.ID: MailboxRole]) {
        self.previousMailboxes = previousMailboxes
    }
}
