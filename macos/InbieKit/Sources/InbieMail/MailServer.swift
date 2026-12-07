/// An IMAP or SMTP server.
public struct MailServer: Sendable, Hashable {
    public var host: String
    public var port: Int
    public var security: ConnectionSecurity

    public init(host: String = "", port: Int = 0, security: ConnectionSecurity = .tls) {
        self.host = host
        self.port = port
        self.security = security
    }
}
