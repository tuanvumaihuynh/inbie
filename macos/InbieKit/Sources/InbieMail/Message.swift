import Foundation

public struct Message: Sendable, Hashable, Identifiable {
    public var id: String
    public var threadID: String
    /// Nil when the store does not say.
    public var accountID: Account.ID?
    public var from: Address
    public var to: [Address]
    public var cc: [Address]
    /// The receiving address. A sent message or a draft carries the address it is from.
    public var deliveredTo: String
    public var subject: String
    public var date: Date
    public var isSeen: Bool
    public var isFlagged: Bool
    public var isAnswered: Bool
    /// Spam is `.junk`, and the trash `.trash`, whatever other role the message has.
    public var mailbox: MailboxRole
    public var labelIDs: Set<MailLabel.ID>
    public var body: MessageBody
    public var attachments: [Attachment]
    /// The person loaded the message's remote content, which it keeps loading.
    public var allowsRemoteContent: Bool
    /// The sender is a trusted address or in a trusted domain, an address mail was sent to, or one of
    /// the person's own addresses.
    public var isFromTrustedSender: Bool
    /// The domain Always Load offers for the sender's whole organization: the registrable domain of
    /// its address, such as example.co.uk for news@mail.example.co.uk; empty when there is none.
    public var senderTrustDomain: String

    public init(
        id: String,
        threadID: String,
        from: Address,
        to: [Address],
        cc: [Address] = [],
        deliveredTo: String,
        subject: String,
        date: Date,
        isSeen: Bool,
        isFlagged: Bool = false,
        isAnswered: Bool = false,
        mailbox: MailboxRole,
        labelIDs: Set<MailLabel.ID> = [],
        body: MessageBody,
        attachments: [Attachment] = [],
        accountID: Account.ID? = nil,
        allowsRemoteContent: Bool = false,
        isFromTrustedSender: Bool = false,
        senderTrustDomain: String = ""
    ) {
        self.id = id
        self.threadID = threadID
        self.from = from
        self.to = to
        self.cc = cc
        self.deliveredTo = deliveredTo
        self.subject = subject
        self.date = date
        self.isSeen = isSeen
        self.isFlagged = isFlagged
        self.isAnswered = isAnswered
        self.mailbox = mailbox
        self.labelIDs = labelIDs
        self.body = body
        self.attachments = attachments
        self.accountID = accountID
        self.allowsRemoteContent = allowsRemoteContent
        self.isFromTrustedSender = isFromTrustedSender
        self.senderTrustDomain = senderTrustDomain
    }
}
