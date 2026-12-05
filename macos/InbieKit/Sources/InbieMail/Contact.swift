public struct Contact: Sendable, Hashable, Identifiable {
    public var email: String
    public var name: String

    public var id: String {
        email
    }

    public init(email: String, name: String) {
        self.email = email
        self.name = name
    }
}
