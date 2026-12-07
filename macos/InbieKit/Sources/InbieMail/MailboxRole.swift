public enum MailboxRole: Sendable, Hashable, CaseIterable {
    case inbox
    case sent
    case drafts
    case archive
    case trash
    case all
    /// The core's junk mailbox, which the app calls Spam.
    case junk

    /// The name the app shows.
    public var displayName: String {
        switch self {
        case .inbox: "Inbox"
        case .sent: "Sent"
        case .drafts: "Drafts"
        case .archive: "Archive"
        case .trash: "Trash"
        case .all: "All Mail"
        case .junk: "Spam"
        }
    }
}
