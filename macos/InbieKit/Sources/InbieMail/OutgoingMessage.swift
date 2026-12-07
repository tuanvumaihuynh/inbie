/// A new message to send.
public struct OutgoingMessage: Sendable, Hashable {
    public var from: String
    public var to: [Address]
    public var cc: [Address]
    public var bcc: [Address]
    public var subject: String
    public var body: String
    /// Up to 25 MB in all.
    public var attachments: [OutgoingAttachment]
    /// The draft the message was written in, deleted once the message is in the outbox.
    public var draftID: Draft.ID?

    public init(
        from: String,
        to: [Address],
        cc: [Address] = [],
        bcc: [Address] = [],
        subject: String,
        body: String,
        attachments: [OutgoingAttachment] = [],
        draftID: Draft.ID? = nil
    ) {
        self.from = from
        self.to = to
        self.cc = cc
        self.bcc = bcc
        self.subject = subject
        self.body = body
        self.attachments = attachments
        self.draftID = draftID
    }
}
