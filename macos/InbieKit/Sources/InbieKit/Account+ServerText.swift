import InbieMail

extension Inbie_V1_Account {
    /// Where mail comes in, such as `imap.example.org:993 · TLS`.
    public var incomingServerText: String {
        let security: ConnectionSecurity? =
            switch imapSecurity {
            case .tls: .tls
            case .starttls: .startTLS
            case .unspecified, .UNRECOGNIZED: nil
            }
        return serverText(host: imapHost, port: imapPort, security: security)
    }

    /// Where mail goes out.
    public var outgoingServerText: String {
        let security: ConnectionSecurity? =
            switch smtpSecurity {
            case .tls: .tls
            case .starttls: .startTLS
            case .unspecified, .UNRECOGNIZED: nil
            }
        return serverText(host: smtpHost, port: smtpPort, security: security)
    }

    private func serverText(host: String, port: Int32, security: ConnectionSecurity?) -> String {
        guard !host.isEmpty else {
            return "—"
        }
        let address = port > 0 ? "\(host):\(port)" : host
        guard let security else {
            return address
        }
        return "\(address) · \(security.name)"
    }
}
