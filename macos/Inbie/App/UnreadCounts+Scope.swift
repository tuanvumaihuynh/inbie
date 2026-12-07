import InbieMail

extension UnreadCounts {
    func count(in scope: MailScope) -> Int {
        switch scope {
        case .allInboxes:
            allInboxes
        case .space(let id):
            spaces[id] ?? 0
        case .flagged:
            flagged
        case .mailbox(let role):
            mailboxes[role] ?? 0
        case .mailboxID:
            0
        }
    }
}
