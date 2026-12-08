public struct NewSpace: Sendable, Hashable {
    public var name: String
    public var color: SpaceColor
    public var symbol: String
    public var routes: [Route]
    /// The top-level Space the new Space goes inside.
    public var parentID: Space.ID?

    public init(name: String, color: SpaceColor, symbol: String, routes: [Route], parentID: Space.ID? = nil) {
        self.name = name
        self.color = color
        self.symbol = symbol
        self.routes = routes
        self.parentID = parentID
    }

    /// Create Space waits for a name and at least one route.
    public var isReady: Bool {
        !name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && !routes.isEmpty
    }
}
