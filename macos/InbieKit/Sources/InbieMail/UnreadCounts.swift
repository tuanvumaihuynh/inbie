public struct UnreadCounts: Sendable, Hashable {
    public var allInboxes: Int
    public var spaces: [Space.ID: Int]
    public var flagged: Int
    public var mailboxes: [MailboxRole: Int]

    public init(
        allInboxes: Int = 0,
        spaces: [Space.ID: Int] = [:],
        flagged: Int = 0,
        mailboxes: [MailboxRole: Int] = [:]
    ) {
        self.allInboxes = allInboxes
        self.spaces = spaces
        self.flagged = flagged
        self.mailboxes = mailboxes
    }
}
