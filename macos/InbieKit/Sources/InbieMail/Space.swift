public struct Space: Sendable, Hashable, Identifiable {
    public var id: String
    public var name: String
    public var color: SpaceColor
    public var symbol: String
    public var routes: [Route]

    public init(id: String, name: String, color: SpaceColor, symbol: String, routes: [Route]) {
        self.id = id
        self.name = name
        self.color = color
        self.symbol = symbol
        self.routes = routes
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
