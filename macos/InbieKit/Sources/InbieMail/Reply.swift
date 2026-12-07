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
    public var cc: [Address]
    public var bcc: [Address]
    public var body: String
    /// Up to 25 MB in all. A forward also carries the earlier message's attachments.
    public var attachments: [OutgoingAttachment]
    /// The draft the reply was written in, deleted once the reply is in the outbox.
    public var draftID: Draft.ID?

    public init(
        threadID: MailThread.ID,
        messageID: Message.ID,
        mode: Mode,
        fromOverride: String? = nil,
        to: [Address],
        cc: [Address] = [],
        bcc: [Address] = [],
        body: String,
        attachments: [OutgoingAttachment] = [],
        draftID: Draft.ID? = nil
    ) {
        self.threadID = threadID
        self.messageID = messageID
        self.mode = mode
        self.fromOverride = fromOverride
        self.to = to
        self.cc = cc
        self.bcc = bcc
        self.body = body
        self.attachments = attachments
        self.draftID = draftID
    }
}
