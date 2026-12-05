public struct Reply: Sendable, Hashable {
    public enum Mode: Sendable, Hashable, CaseIterable {
        case reply
        case replyAll
        case forward
    }

    public var threadID: MailThread.ID
    public var messageID: Message.ID
    public var mode: Mode
    public var fromOverride: String?
    public var to: [Address]
    public var body: String

    public init(
        threadID: MailThread.ID,
        messageID: Message.ID,
        mode: Mode,
        fromOverride: String? = nil,
        to: [Address],
        body: String
    ) {
        self.threadID = threadID
        self.messageID = messageID
        self.mode = mode
        self.fromOverride = fromOverride
        self.to = to
        self.body = body
    }
}
