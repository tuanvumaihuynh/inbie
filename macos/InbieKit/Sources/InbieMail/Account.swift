/// One IMAP login, and the SMTP server that sends its mail with the same username and password.
public struct Account: Sendable, Hashable, Identifiable {
    public var id: String
    public var email: String
    public var provider: MailProvider
    public var incoming: MailServer
    public var outgoing: MailServer
    /// The username that signs in to both servers.
    public var username: String
    public var status: AccountStatus
    /// What went wrong, in the core's words for people; nil while the sync goes well.
    public var statusMessage: String?

    public init(
        id: String,
        email: String,
        provider: MailProvider = .other,
        incoming: MailServer = MailServer(),
        outgoing: MailServer = MailServer(),
        username: String = "",
        status: AccountStatus = .ok,
        statusMessage: String? = nil
    ) {
        self.id = id
        self.email = email
        self.provider = provider
        self.incoming = incoming
        self.outgoing = outgoing
        self.username = username
        self.status = status
        self.statusMessage = statusMessage
    }
}
