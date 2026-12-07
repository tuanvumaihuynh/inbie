/// A mailbox of an account: a folder, a Gmail label, or one with a role. The counts are of threads,
/// as the mailbox's list shows them.
public struct Mailbox: Sendable, Hashable, Identifiable {
    public var id: String
    public var accountID: Account.ID
    /// The last part of the path.
    public var name: String
    /// The whole path on the server.
    public var path: String
    /// The closest mailbox above it in the path; nil at the top.
    public var parentID: Mailbox.ID?
    /// Nil for a folder or a label.
    public var role: MailboxRole?
    public var unreadCount: Int
    public var totalCount: Int

    public init(
        id: String,
        accountID: Account.ID,
        name: String,
        path: String? = nil,
        parentID: Mailbox.ID? = nil,
        role: MailboxRole? = nil,
        unreadCount: Int = 0,
        totalCount: Int = 0
    ) {
        self.id = id
        self.accountID = accountID
        self.name = name
        self.path = path ?? name
        self.parentID = parentID
        self.role = role
        self.unreadCount = unreadCount
        self.totalCount = totalCount
    }
}

/// A mailbox with the ones nested below it, for an `OutlineGroup` or a `List` with children.
public struct MailboxNode: Sendable, Hashable, Identifiable {
    public var mailbox: Mailbox
    /// Nil for a mailbox with none below it, so an outline shows no disclosure triangle.
    public var children: [MailboxNode]?

    public var id: Mailbox.ID {
        mailbox.id
    }

    public init(mailbox: Mailbox, children: [MailboxNode]? = nil) {
        self.mailbox = mailbox
        self.children = children
    }

    /// The mailboxes nested by their parents, in the order given. A mailbox whose parent is not
    /// among them sits at the top.
    public static func outline(of mailboxes: [Mailbox]) -> [MailboxNode] {
        let ids = Set(mailboxes.map(\.id))
        var children: [Mailbox.ID: [Mailbox]] = [:]
        var roots: [Mailbox] = []
        for mailbox in mailboxes {
            if let parentID = mailbox.parentID, parentID != mailbox.id, ids.contains(parentID) {
                children[parentID, default: []].append(mailbox)
            } else {
                roots.append(mailbox)
            }
        }
        var visited: Set<Mailbox.ID> = []
        func node(_ mailbox: Mailbox) -> MailboxNode {
            visited.insert(mailbox.id)
            // A loop in the parents would never end.
            let below = (children[mailbox.id] ?? []).filter { !visited.contains($0.id) }.map(node)
            return MailboxNode(mailbox: mailbox, children: below.isEmpty ? nil : below)
        }
        return roots.map(node)
    }
}
