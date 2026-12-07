import Testing

@testable import InbieKit

private let accountService = "/inbie.v1.AccountService/"

@Suite(.timeLimit(.minutes(1)))
struct AccountClientTests {
    @Test
    func addsAnAccountWithBothServers() async throws {
        let answer = Inbie_V1_AddAccountResponse.with { $0.account = .with { $0.id = "4" } }
        let request = Inbie_V1_AddAccountRequest.with {
            $0.email = "me@example.com"
            $0.password = "secret"
            $0.imapHost = "imap.example.com"
            $0.imapPort = 993
            $0.imapSecurity = .tls
            $0.smtpHost = "smtp.example.com"
            $0.smtpPort = 587
            $0.smtpSecurity = .starttls
        }

        try await withStubCore([accountService + "AddAccount": try ok(answer)]) { server, client in
            let account = try await client.addAccount(request)

            #expect(account.id == "4")
            let received: Inbie_V1_AddAccountRequest = try sent(to: accountService + "AddAccount", of: server)
            #expect(received == request)
            #expect(received.smtpHost == "smtp.example.com")
            #expect(received.smtpPort == 587)
            #expect(received.smtpSecurity == .starttls)
        }
    }

    @Test
    func removesAnAccount() async throws {
        let routes = [accountService + "RemoveAccount": try ok(Inbie_V1_RemoveAccountResponse())]

        try await withStubCore(routes) { server, client in
            try await client.removeAccount(id: "4")

            let received: Inbie_V1_RemoveAccountRequest = try sent(to: accountService + "RemoveAccount", of: server)
            #expect(received.id == "4")
        }
    }
}
