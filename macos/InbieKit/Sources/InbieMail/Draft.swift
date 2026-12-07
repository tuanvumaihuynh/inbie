import Foundation

/// A message being written, kept in its account's Drafts mailbox. Its ID is the ID of the message
/// that holds it; a save keeps it.
public struct Draft: Sendable, Hashable, Identifiable {
    public var id: String
    public var accountID: Account.ID
    /// A draft another app wrote is always new.
    public var kind: ComposeKind
    /// The message a reply answers or a forward passes on; nil for a new message.
    public var answeredMessageID: Message.ID?
    public var from: String
    public var to: [Address]
    public var cc: [Address]
    public var bcc: [Address]
    public var subject: String
    /// Plain text, without the earlier mail a reply quotes.
    public var body: String
    /// Keep one in the next save or the send with `OutgoingAttachment.stored(messageID: id, …)`.
    public var attachments: [Attachment]
    public var savedAt: Date?

    public init(
        id: String,
        accountID: Account.ID,
        kind: ComposeKind = .new,
        answeredMessageID: Message.ID? = nil,
        from: String,
        to: [Address] = [],
        cc: [Address] = [],
        bcc: [Address] = [],
        subject: String = "",
        body: String = "",
        attachments: [Attachment] = [],
        savedAt: Date? = nil
    ) {
        self.id = id
        self.accountID = accountID
        self.kind = kind
        self.answeredMessageID = answeredMessageID
        self.from = from
        self.to = to
        self.cc = cc
        self.bcc = bcc
        self.subject = subject
        self.body = body
        self.attachments = attachments
        self.savedAt = savedAt
    }
}

/// What `saveDraft` keeps: the draft's latest version, replacing the earlier one.
public struct DraftContent: Sendable, Hashable {
    /// Nil for a new draft.
    public var draftID: Draft.ID?
    public var kind: ComposeKind
    /// The message a reply answers or a forward passes on; nil for a new message.
    public var answeredMessageID: Message.ID?
    public var from: String
    public var to: [Address]
    public var cc: [Address]
    public var bcc: [Address]
    public var subject: String
    public var body: String
    public var attachments: [OutgoingAttachment]

    public init(
        draftID: Draft.ID? = nil,
        kind: ComposeKind = .new,
        answeredMessageID: Message.ID? = nil,
        from: String,
        to: [Address] = [],
        cc: [Address] = [],
        bcc: [Address] = [],
        subject: String = "",
        body: String = "",
        attachments: [OutgoingAttachment] = []
    ) {
        self.draftID = draftID
        self.kind = kind
        self.answeredMessageID = answeredMessageID
        self.from = from
        self.to = to
        self.cc = cc
        self.bcc = bcc
        self.subject = subject
        self.body = body
        self.attachments = attachments
    }
}
