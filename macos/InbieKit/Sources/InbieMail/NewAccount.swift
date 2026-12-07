/// An account to add. The core logs in to both servers before it saves anything.
public struct NewAccount: Sendable, Hashable {
    /// The servers the person typed in.
    public struct Servers: Sendable, Hashable {
        public var incoming: MailServer
        public var outgoing: MailServer
        /// Empty for the email address.
        public var username: String

        public init(incoming: MailServer, outgoing: MailServer, username: String = "") {
            self.incoming = incoming
            self.outgoing = outgoing
            self.username = username
        }
    }

    public var email: String
    public var password: String
    /// Nil lets the core find the servers, as `discoverServers(for:)` does.
    public var servers: Servers?

    public init(email: String, password: String, servers: Servers? = nil) {
        self.email = email
        self.password = password
        self.servers = servers
    }
}
