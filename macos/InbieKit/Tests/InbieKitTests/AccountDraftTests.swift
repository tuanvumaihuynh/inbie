import Testing

@testable import InbieKit

struct AccountDraftTests {
    @Test(arguments: [
        ("jane@gmail.com", true),
        ("jane@googlemail.com", true),
        (" Jane@GMail.com ", true),
        ("jane@gmail.com.example.org", false),
        ("jane@example.org", false),
        ("@gmail.com", false),
        ("gmail.com", false),
    ])
    func knowsAGmailAddress(email: String, isGmail: Bool) {
        var draft = AccountDraft()
        draft.email = email

        #expect(draft.isGmail == isGmail)
    }

    @Test
    func sendsOnlyTheEmailAndAppPasswordForGmail() {
        var draft = AccountDraft()
        draft.email = " jane@gmail.com "
        draft.password = " abcd efgh\u{a0}ijkl mnop\n"
        // Left from before the address was a Gmail one.
        draft.incoming.host = "imap.example.org"
        draft.username = "jane"

        #expect(
            draft.request
                == .with {
                    $0.email = "jane@gmail.com"
                    $0.password = "abcdefghijklmnop"
                })
    }

    @Test
    func sendsBothServersForAnotherAddress() {
        var draft = other()
        draft.password = " two words "
        draft.username = " jane "
        draft.incoming.security = .startTLS
        draft.outgoing.port = " 2525 "

        #expect(
            draft.request
                == .with {
                    $0.email = "jane@example.org"
                    $0.password = " two words "
                    $0.imapHost = "imap.example.org"
                    $0.imapPort = 143
                    $0.imapSecurity = .starttls
                    $0.smtpHost = "smtp.example.org"
                    $0.smtpPort = 2525
                    $0.smtpSecurity = .tls
                    $0.username = "jane"
                })
    }

    @Test(arguments: ["email", "password", "imapHost", "imapPort", "smtpHost", "smtpPort"])
    func waitsForEveryRequiredField(missing: String) {
        var draft = other()
        switch missing {
        case "email": draft.email = "jane"
        case "password": draft.password = ""
        case "imapHost": draft.incoming.host = " "
        case "imapPort": draft.incoming.port = "0"
        case "smtpHost": draft.outgoing.host = ""
        default: draft.outgoing.port = "70000"
        }

        #expect(draft.request == nil)
    }

    @Test
    func waitsForAnAppPasswordThatIsMoreThanSpaces() {
        var draft = AccountDraft()
        draft.email = "jane@gmail.com"
        draft.password = "    "

        #expect(draft.request == nil)
    }

    @Test(arguments: [
        (ServerDraft.Service.imap, "993", "143"),
        (ServerDraft.Service.smtp, "465", "587"),
    ])
    func movesADefaultPortWithTheSecurity(service: ServerDraft.Service, tls: String, startTLS: String) {
        var server = ServerDraft(service)
        #expect(server.port == tls)

        server.security = .startTLS
        #expect(server.port == startTLS)

        server.security = .tls
        #expect(server.port == tls)
    }

    @Test
    func keepsAChosenPortWhenTheSecurityChanges() {
        var server = ServerDraft(.imap)
        server.port = "1993"

        server.security = .startTLS

        #expect(server.port == "1993")
    }

    private func other() -> AccountDraft {
        var draft = AccountDraft()
        draft.email = "jane@example.org"
        draft.password = "secret"
        draft.incoming.host = "imap.example.org"
        draft.outgoing.host = "smtp.example.org"
        return draft
    }
}
