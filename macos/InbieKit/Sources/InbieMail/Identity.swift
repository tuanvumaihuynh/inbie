public struct Identity: Sendable, Hashable, Identifiable {
    public var address: String
    public var name: String
    public var provider: String
    public var spaceID: Space.ID?

    public var id: String {
        address
    }

    public init(address: String, name: String, provider: String, spaceID: Space.ID? = nil) {
        self.address = address
        self.name = name
        self.provider = provider
        self.spaceID = spaceID
    }

    // No fallback to another identity: sending from a different address would reveal it.
    public static func sending(as address: String, among identities: [Identity]) throws -> Identity {
        let route = Route(pattern: address)
        func first(wildcard: Bool) -> Identity? {
            identities.first { identity in
                let candidate = Route(pattern: identity.address)
                return candidate.isWildcard == wildcard && candidate.matches(address)
            }
        }
        guard !route.isWildcard, var identity = first(wildcard: false) ?? first(wildcard: true) else {
            throw MailStoreError.noIdentity(for: address)
        }
        // A `*@domain` Space sends from the address the mail came to, never from the pattern.
        if Route(pattern: identity.address).isWildcard {
            identity.address = address
        }
        return identity
    }
}
