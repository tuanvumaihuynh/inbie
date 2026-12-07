import InbieMail

extension MailScope {
    static let mailboxRows: [MailScope] = [
        .flagged, .mailbox(.drafts), .mailbox(.sent), .mailbox(.archive), .mailbox(.junk), .mailbox(.trash),
    ]

    func title(among spaces: [Space]) -> String {
        switch self {
        case .allInboxes:
            "All Inboxes"
        case .space(let id):
            spaces.first { $0.id == id }?.name ?? ""
        case .flagged:
            "Flagged"
        case .mailbox(.inbox):
            "Inbox"
        case .mailbox(.sent):
            "Sent"
        case .mailbox(.drafts):
            "Drafts"
        case .mailbox(.archive):
            "Archive"
        case .mailbox(.trash):
            "Trash"
        case .mailbox(.all):
            "All Mail"
        case .mailbox(.junk):
            MailboxRole.junk.displayName
        case .mailboxID:
            ""
        }
    }

    var symbolName: String {
        switch self {
        case .allInboxes, .mailbox(.inbox), .mailbox(.all):
            "tray.2"
        case .space:
            "tray"
        case .flagged:
            "flag"
        case .mailbox(.sent):
            "paperplane"
        case .mailbox(.drafts):
            "doc"
        case .mailbox(.archive):
            "archivebox"
        case .mailbox(.trash):
            "trash"
        case .mailbox(.junk):
            "xmark.bin"
        case .mailboxID:
            "folder"
        }
    }
}
