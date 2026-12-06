import Testing

@testable import InbieKit

struct AccountServerTextTests {
    @Test
    func namesTheHostPortAndSecurity() {
        let account = Inbie_V1_Account.with {
            $0.imapHost = "imap.example.org"
            $0.imapPort = 993
            $0.imapSecurity = .tls
            $0.smtpHost = "smtp.example.org"
            $0.smtpPort = 1587
            $0.smtpSecurity = .starttls
        }

        #expect(account.incomingServerText == "imap.example.org:993 · TLS")
        #expect(account.outgoingServerText == "smtp.example.org:1587 · STARTTLS")
    }

    @Test
    func leavesOutWhatIsUnknown() {
        let account = Inbie_V1_Account.with { $0.imapHost = "imap.example.org" }

        #expect(account.incomingServerText == "imap.example.org")
        #expect(account.outgoingServerText == "—")
    }
}
