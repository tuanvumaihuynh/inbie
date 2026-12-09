import Foundation

/// An address, or a domain with its subdomains, whose mail loads remote images when only trusted
/// senders do.
public struct TrustedSender: Sendable, Hashable, Identifiable {
    /// A lowercase address, or a lowercase domain such as `example.com`.
    public var sender: String
    public var trustedAt: Date

    public var id: String { sender }

    public var isDomain: Bool { !sender.contains("@") }

    public init(sender: String, trustedAt: Date) {
        self.sender = sender
        self.trustedAt = trustedAt
    }

    /// Whether mail from `email` comes from this sender: the same address, or an address in the
    /// domain or below it.
    public func covers(_ email: String) -> Bool {
        let email = email.lowercased()
        guard isDomain else {
            return email == sender
        }
        guard let at = email.lastIndex(of: "@") else {
            return false
        }
        let host = email[email.index(after: at)...]
        return host == sender || host.hasSuffix("." + sender)
    }
}
