public struct Account: Sendable, Hashable, Identifiable {
    public var id: String
    public var email: String

    public init(id: String, email: String) {
        self.id = id
        self.email = email
    }
}
