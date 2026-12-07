import InbieMail

extension MailServer {
    /// Such as `imap.example.org:993 (TLS)`, or a dash while the host is unknown.
    public var text: String {
        guard !host.isEmpty else {
            return "—"
        }
        let address = port > 0 ? "\(host):\(port)" : host
        return "\(address) (\(security.name))"
    }
}
