/// The Spaces whose inner Spaces the sidebar hides, kept as text for `@AppStorage`. A Space not listed
/// shows the Spaces inside it.
public struct CollapsedSpaces: Sendable, Hashable, RawRepresentable {
    public private(set) var ids: Set<Space.ID>

    public init(_ ids: Set<Space.ID> = []) {
        self.ids = ids
    }

    /// IDs one per line, as `rawValue` writes them.
    public init(rawValue: String) {
        ids = Set(rawValue.split(separator: "\n").map(String.init))
    }

    public var rawValue: String {
        ids.sorted().joined(separator: "\n")
    }

    public func contains(_ id: Space.ID) -> Bool {
        ids.contains(id)
    }

    public mutating func setCollapsed(_ isCollapsed: Bool, _ id: Space.ID) {
        if isCollapsed {
            ids.insert(id)
        } else {
            ids.remove(id)
        }
    }
}
