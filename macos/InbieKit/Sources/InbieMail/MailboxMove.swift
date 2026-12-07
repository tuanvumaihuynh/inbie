import Foundation

/// What an archive, a delete, a move or a Spam change took from where it was. `undo` takes it back.
public struct MailboxMove: Sendable, Hashable, Identifiable {
    /// A message the move took from where it was.
    public struct MovedMessage: Sendable, Hashable {
        public var messageID: Message.ID
        /// The role the message had; nil for mail only in a folder with no role.
        public var role: MailboxRole?
        /// The mailbox the message left; nil when only a Gmail label changed.
        public var mailboxID: Mailbox.ID?
        /// The Gmail label the move added; nil when it added none.
        public var labelID: Mailbox.ID?

        public init(
            messageID: Message.ID,
            role: MailboxRole?,
            mailboxID: Mailbox.ID? = nil,
            labelID: Mailbox.ID? = nil
        ) {
            self.messageID = messageID
            self.role = role
            self.mailboxID = mailboxID
            self.labelID = labelID
        }
    }

    /// Opaque: lets a store find what it needs to take the move back.
    public var id: String
    public var messages: [MovedMessage]

    /// The move changed nothing, so there is nothing to undo.
    public var isEmpty: Bool {
        messages.isEmpty
    }

    /// The role each message had. Mail only in a folder with no role counts as archived.
    public var previousMailboxes: [Message.ID: MailboxRole] {
        Dictionary(
            messages.map { ($0.messageID, $0.role ?? .archive) },
            uniquingKeysWith: { first, _ in first }
        )
    }

    public init(id: String = UUID().uuidString, messages: [MovedMessage]) {
        self.id = id
        self.messages = messages
    }

    public init(id: String = UUID().uuidString, previousMailboxes: [Message.ID: MailboxRole]) {
        self.init(
            id: id,
            messages: previousMailboxes.sorted { $0.key < $1.key }.map {
                MovedMessage(messageID: $0.key, role: $0.value)
            }
        )
    }
}
