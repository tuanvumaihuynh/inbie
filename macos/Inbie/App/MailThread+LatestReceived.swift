import InbieMail

extension MailThread {
    var latestReceived: Message? {
        messages.last { $0.mailbox != .sent && $0.mailbox != .drafts }
    }

    /// What a reply answers: the latest received message, or the latest sent one when none was received.
    var messageToAnswer: Message? {
        latestReceived ?? messages.last { $0.mailbox != .drafts }
    }
}
