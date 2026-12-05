public struct RouteCandidate: Sendable, Hashable, Identifiable {
    public var address: String
    public var provider: String?

    public var id: String {
        address
    }

    public init(address: String, provider: String? = nil) {
        self.address = address
        self.provider = provider
    }
}
