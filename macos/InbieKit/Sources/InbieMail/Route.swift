public struct Route: Sendable, Hashable {
    public var pattern: String

    public var isWildcard: Bool {
        pattern.hasPrefix("*@")
    }

    public init(pattern: String) {
        self.pattern = pattern
    }

    public func matches(_ address: String) -> Bool {
        let pattern = pattern.lowercased()
        let address = address.lowercased()
        guard isWildcard else {
            return pattern == address
        }
        guard let at = address.lastIndex(of: "@"), at != address.startIndex else {
            return false
        }
        return address[at...] == pattern.dropFirst()
    }
}
