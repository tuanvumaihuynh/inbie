public struct Address: Sendable, Hashable {
    public var name: String?
    public var email: String

    public init(name: String? = nil, email: String) {
        self.name = name
        self.email = email
    }
}

extension Address {
    /// The part of the address after the @, lowercased; empty when there is none.
    public var domain: String {
        guard let at = email.lastIndex(of: "@") else {
            return ""
        }
        return email[email.index(after: at)...].lowercased()
    }
}
