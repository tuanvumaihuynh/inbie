public enum MailScope: Sendable, Hashable {
    case allInboxes
    case space(Space.ID)
    case flagged
    case mailbox(MailboxRole)
}
