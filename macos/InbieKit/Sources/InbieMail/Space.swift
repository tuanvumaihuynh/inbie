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
}
