public enum MailScope: Sendable, Hashable {
    case allInboxes
    /// The inbox mail of a Space.
    case space(Space.ID)
    case flagged
    /// The mail with this role across accounts.
    case mailbox(MailboxRole)
    /// The mail of one mailbox of one account: a folder, a Gmail label, or one with a role.
    case mailboxID(Mailbox.ID)
}
