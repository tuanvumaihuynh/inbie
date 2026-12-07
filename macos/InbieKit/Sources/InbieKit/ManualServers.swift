import InbieMail

/// The servers typed into Add Account when the core found none for the address.
public struct ManualServers: Sendable, Hashable {
    /// Empty for the email address.
    public var username = ""
    public var incoming = ServerDraft(.imap)
    public var outgoing = ServerDraft(.smtp)

    public init() {}

    /// What `addAccount` takes, or nil until both hosts and ports are filled in.
    public var servers: NewAccount.Servers? {
        guard !incoming.trimmedHost.isEmpty, let incomingPort = incoming.portNumber,
            !outgoing.trimmedHost.isEmpty, let outgoingPort = outgoing.portNumber
        else {
            return nil
        }
        return NewAccount.Servers(
            incoming: MailServer(host: incoming.trimmedHost, port: Int(incomingPort), security: incoming.security),
            outgoing: MailServer(host: outgoing.trimmedHost, port: Int(outgoingPort), security: outgoing.security),
            username: username.trimmingCharacters(in: .whitespacesAndNewlines)
        )
    }

    /// The ports and security in one line, such as `IMAP 993 TLS · SMTP 465 TLS`, for the collapsed
    /// Additional Settings.
    public var summary: String {
        "IMAP \(incoming.trimmedPort) \(incoming.security.name) · SMTP \(outgoing.trimmedPort) \(outgoing.security.name)"
    }
}
