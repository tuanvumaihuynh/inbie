/// How a connection to a mail server is encrypted.
public enum ConnectionSecurity: Sendable, Hashable, CaseIterable {
    case tls
    case startTLS

    public var name: String {
        switch self {
        case .tls: "TLS"
        case .startTLS: "STARTTLS"
        }
    }
}
