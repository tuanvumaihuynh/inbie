import InbieMail

struct AvatarContent {
    var initials: String
    /// The same for an email address on every launch, unlike `hashValue`.
    var seed: Int

    init(_ address: Address) {
        let name = address.name ?? address.email
        initials = name.split(whereSeparator: \.isWhitespace).prefix(2).compactMap(\.first).map(String.init)
            .joined()
            .uppercased()
        seed = address.email.lowercased().unicodeScalars.reduce(0) { ($0 &* 31 &+ Int($1.value)) & 0xFF_FFFF }
    }
}
