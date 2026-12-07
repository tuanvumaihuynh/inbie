/// The servers the core found for an email address.
public struct ServerDiscovery: Sendable, Hashable {
    /// Where the servers were found.
    public enum Source: Sendable, Hashable, CaseIterable {
        /// The core's own table of providers.
        case preset
        /// The config file the domain serves.
        case autoconfig
        /// The shared database of providers.
        case ispdb
        /// The domain's SRV records.
        case srv
        /// The provider the domain's MX record names.
        case mx
        case unknown
    }

    public var incoming: MailServer
    public var outgoing: MailServer
    /// The username that signs in to both servers.
    public var username: String
    public var provider: MailProvider
    public var source: Source

    public init(
        incoming: MailServer,
        outgoing: MailServer,
        username: String,
        provider: MailProvider,
        source: Source
    ) {
        self.incoming = incoming
        self.outgoing = outgoing
        self.username = username
        self.provider = provider
        self.source = source
    }
}
