public enum MailboxRole: Sendable, Hashable, CaseIterable {
    case inbox
    case sent
    case drafts
    case archive
    case trash
    case all
}
