import Foundation

public struct ThreadSummary: Sendable, Hashable, Identifiable {
    public var id: MailThread.ID
    public var spaceID: Space.ID?
    public var subject: String
    public var sender: Address
    public var snippet: String
    public var date: Date
    public var messageCount: Int
    public var hasUnread: Bool
    public var isFlagged: Bool
    public var labelIDs: [MailLabel.ID]
    public var deliveredTo: String

    public init(
        id: MailThread.ID,
        spaceID: Space.ID?,
        subject: String,
        sender: Address,
        snippet: String,
        date: Date,
        messageCount: Int,
        hasUnread: Bool,
        isFlagged: Bool,
        labelIDs: [MailLabel.ID],
        deliveredTo: String
    ) {
        self.id = id
        self.spaceID = spaceID
        self.subject = subject
        self.sender = sender
        self.snippet = snippet
        self.date = date
        self.messageCount = messageCount
        self.hasUnread = hasUnread
        self.isFlagged = isFlagged
        self.labelIDs = labelIDs
        self.deliveredTo = deliveredTo
    }
}
