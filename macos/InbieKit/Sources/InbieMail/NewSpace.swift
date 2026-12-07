public struct NewSpace: Sendable, Hashable {
    public var name: String
    public var color: SpaceColor
    public var symbol: String
    public var routes: [Route]

    public init(name: String, color: SpaceColor, symbol: String, routes: [Route]) {
        self.name = name
        self.color = color
        self.symbol = symbol
        self.routes = routes
    }

    /// Create Space waits for a name and at least one route.
    public var isReady: Bool {
        !name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && !routes.isEmpty
    }
}
