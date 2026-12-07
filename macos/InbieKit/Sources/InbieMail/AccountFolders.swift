/// One account's part of the sidebar: its folders and Gmail labels, nested, without the mailboxes
/// that have a role, which the sidebar shows across accounts.
public struct AccountFolders: Sendable, Hashable, Identifiable {
    public var account: Account
    public var folders: [MailboxNode]
    /// The unread threads of all its folders and labels, which the header shows while collapsed.
    public var unreadCount: Int

    public var id: Account.ID {
        account.id
    }

    public init(account: Account, folders: [MailboxNode], unreadCount: Int) {
        self.account = account
        self.folders = folders
        self.unreadCount = unreadCount
    }

    /// Each account in the order given, with its folders in the order the store gave them.
    public static func sections(of accounts: [Account], mailboxes: [Mailbox]) -> [AccountFolders] {
        let folders = Dictionary(grouping: mailboxes.filter { $0.role == nil }, by: \.accountID)
        return accounts.map { account in
            let own = folders[account.id] ?? []
            return AccountFolders(
                account: account,
                folders: MailboxNode.outline(of: own),
                unreadCount: own.reduce(0) { $0 + $1.unreadCount }
            )
        }
    }
}
