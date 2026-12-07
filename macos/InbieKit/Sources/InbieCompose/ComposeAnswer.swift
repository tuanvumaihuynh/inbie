import InbieMail

/// The message a reply or forward answers.
public struct ComposeAnswer: Sendable, Hashable {
    public var threadID: MailThread.ID
    public var messageID: Message.ID
    public var mode: Reply.Mode

    public init(threadID: MailThread.ID, messageID: Message.ID, mode: Reply.Mode) {
        self.threadID = threadID
        self.messageID = messageID
        self.mode = mode
    }

    var kind: ComposeKind {
        mode == .forward ? .forward : .reply
    }
}
