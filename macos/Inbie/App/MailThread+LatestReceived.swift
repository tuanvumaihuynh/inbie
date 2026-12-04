import InbieMail

extension MailThread {
    var latestReceived: Message? {
        messages.last { $0.mailbox != .sent && $0.mailbox != .drafts }
    }
}
