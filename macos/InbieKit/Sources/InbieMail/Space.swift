public struct Space: Sendable, Hashable, Identifiable {
    public var id: String
    public var name: String
    public var color: SpaceColor
    public var symbol: String
    public var routes: [Route]
    /// The top-level Space this Space is inside, which also shows its mail. Spaces nest one level
    /// deep.
    public var parentID: Space.ID?

    public init(
        id: String,
        name: String,
        color: SpaceColor,
        symbol: String,
        routes: [Route],
        parentID: Space.ID? = nil
    ) {
        self.id = id
        self.name = name
        self.color = color
        self.symbol = symbol
        self.routes = routes
        self.parentID = parentID
    }

    /// The Spaces inside the one with the ID, in the order of `spaces`.
    public static func inner(of id: Space.ID, among spaces: [Space]) -> [Space] {
        spaces.filter { $0.parentID == id }
    }

    /// The Spaces the one with the ID can go inside: every top-level Space but itself. A Space that
    /// holds Spaces can go inside none, so nesting stays one level deep.
    public static func parentChoices(for id: Space.ID?, among spaces: [Space]) -> [Space] {
        if let id, !inner(of: id, among: spaces).isEmpty {
            return []
        }
        return spaces.filter { $0.parentID == nil && $0.id != id }
    }

    /// Top-level Spaces, each followed by the Spaces inside it, in the order of `spaces`. A Space
    /// whose parent is missing counts as top-level.
    public static func nested(_ spaces: [Space]) -> [(space: Space, inner: [Space])] {
        let ids = Set(spaces.map(\.id))
        return
            spaces
            .filter { space in space.parentID.map { !ids.contains($0) } ?? true }
            .map { ($0, inner(of: $0.id, among: spaces)) }
    }

    public static func receiving(_ address: String, among spaces: [Space]) -> Space? {
        func first(wildcard: Bool) -> Space? {
            spaces.first { space in
                space.routes.contains { $0.isWildcard == wildcard && $0.matches(address) }
            }
        }
        return first(wildcard: false) ?? first(wildcard: true)
    }

    /// The Space that lists the address, or the pattern, as a route of its own, other than the one
    /// with `excluded`'s ID. The core refuses a route two Spaces list; an address another Space only
    /// covers with a `*@domain` route stays free, as an exact route wins over the pattern.
    public static func listing(_ pattern: String, among spaces: [Space], except excluded: Space.ID? = nil) -> Space? {
        spaces.first { space in
            space.id != excluded
                && space.routes.contains { $0.pattern.caseInsensitiveCompare(pattern) == .orderedSame }
        }
    }
}
