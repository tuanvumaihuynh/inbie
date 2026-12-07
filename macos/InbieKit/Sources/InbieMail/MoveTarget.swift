import Foundation

/// A mailbox a thread can move to: one of its own account's, since mail moves only within an account.
public struct MoveTarget: Sendable, Hashable, Identifiable {
    public var mailbox: Mailbox
    /// How deep the mailbox sits below the account's top folders.
    public var depth: Int

    public var id: Mailbox.ID {
        mailbox.id
    }

    /// The role's name, or the folder's name.
    public var title: String {
        mailbox.role?.displayName ?? mailbox.name
    }

    /// The role's name, or the folder's whole path, so a match found by search says where it is.
    public var path: String {
        mailbox.role?.displayName ?? mailbox.path
    }

    public init(mailbox: Mailbox, depth: Int = 0) {
        self.mailbox = mailbox
        self.depth = depth
    }

    /// The roles a thread is moved to by hand; Spam, Trash, Sent and Drafts have their own actions.
    static let roles: [MailboxRole] = [.inbox, .archive]

    /// The account's Inbox and Archive, then its folders and labels in outline order. Empty for an
    /// unknown account.
    public static func targets(forAccount accountID: Account.ID?, among mailboxes: [Mailbox]) -> [MoveTarget] {
        guard let accountID else {
            return []
        }
        let own = mailboxes.filter { $0.accountID == accountID }
        let roles = roles.compactMap { role in own.first { $0.role == role } }
        var targets = roles.map { MoveTarget(mailbox: $0) }
        func walk(_ nodes: [MailboxNode], depth: Int) {
            for node in nodes {
                targets.append(MoveTarget(mailbox: node.mailbox, depth: depth))
                walk(node.children ?? [], depth: depth + 1)
            }
        }
        walk(MailboxNode.outline(of: own.filter { $0.role == nil }), depth: 0)
        return targets
    }

    /// The targets whose path holds the text, flattened; all of them for blank text.
    public static func filter(_ targets: [MoveTarget], matching text: String) -> [MoveTarget] {
        let text = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else {
            return targets
        }
        return targets.filter { $0.path.localizedStandardContains(text) }.map { MoveTarget(mailbox: $0.mailbox) }
    }

    /// Whether a thread of the account may be dropped on the mailbox.
    public static func accepts(_ mailbox: Mailbox, threadOfAccount accountID: Account.ID?) -> Bool {
        accountID != nil && mailbox.accountID == accountID
    }
}
