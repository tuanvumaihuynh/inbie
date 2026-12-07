import InbieMail
import Testing

@testable import InbieKit

struct AccountStatusTitleTests {
    @Test(arguments: [
        (AccountStatus.syncing, "Syncing…"),
        (.ok, "Up to date"),
        (.authFailed, "Authentication failed"),
        (.connectionError, "Connection error"),
        (.paused, "Paused"),
    ])
    func namesEachStatus(status: AccountStatus, title: String) {
        #expect(status.title == title)
    }

    @Test
    func namesTheHostPortAndSecurity() {
        #expect(MailServer(host: "imap.example.org", port: 993, security: .tls).text == "imap.example.org:993 (TLS)")
        #expect(
            MailServer(host: "smtp.example.org", port: 587, security: .startTLS).text
                == "smtp.example.org:587 (STARTTLS)")
        #expect(MailServer(host: "imap.example.org").text == "imap.example.org (TLS)")
        #expect(MailServer().text == "—")
    }
}
