/// The accounts whose sidebar section is collapsed, kept as text for `@AppStorage`.
public struct CollapsedAccounts: Sendable, Hashable, RawRepresentable {
    public private(set) var ids: Set<Account.ID>

    public init(_ ids: Set<Account.ID> = []) {
        self.ids = ids
    }

    /// IDs one per line, as `rawValue` writes them.
    public init(rawValue: String) {
        ids = Set(rawValue.split(separator: "\n").map(String.init))
    }

    public var rawValue: String {
        ids.sorted().joined(separator: "\n")
    }

    public func contains(_ id: Account.ID) -> Bool {
        ids.contains(id)
    }

    public mutating func setCollapsed(_ isCollapsed: Bool, _ id: Account.ID) {
        if isCollapsed {
            ids.insert(id)
        } else {
            ids.remove(id)
        }
    }

    /// The unread count a header shows: the section's total while collapsed, none while expanded,
    /// where each folder shows its own.
    public func headerCount(of section: AccountFolders) -> Int {
        contains(section.id) ? section.unreadCount : 0
    }
}
