import InbieMail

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
