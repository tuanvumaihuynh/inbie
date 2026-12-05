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

func imapSecurityToProto(_ security: ConnectionSecurity) -> Inbie_V1_ImapSecurity {
    switch security {
    case .tls: .tls
    case .startTLS: .starttls
    }
}

func smtpSecurityToProto(_ security: ConnectionSecurity) -> Inbie_V1_SmtpSecurity {
    switch security {
    case .tls: .tls
    case .startTLS: .starttls
    }
}
