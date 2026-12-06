import Testing

@testable import InbieKit

private let accountService = "/inbie.v1.AccountService/"

@Suite(.timeLimit(.minutes(1)))
struct AccountClientTests {
    @Test
    func addsAnAccountWithBothServers() async throws {
        let answer = Inbie_V1_AddAccountResponse.with { $0.account = .with { $0.id = "4" } }
        var draft = AccountDraft()
        draft.email = "me@example.com"
        draft.password = "secret"
        draft.incoming.host = "imap.example.com"
        draft.outgoing.host = "smtp.example.com"
        draft.outgoing.security = .startTLS
        let request = try #require(draft.request)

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

    @Test(arguments: [
        ("invalid_argument", AddAccountProblem.password("the server refused the password")),
        ("unavailable", AddAccountProblem.other("the server refused the password")),
        ("already_exists", AddAccountProblem.other("the server refused the password")),
    ])
    func placesWhyAnAccountWasNotAdded(code: String, expected: AddAccountProblem) async throws {
        let routes = [accountService + "AddAccount": failure(code, "the server refused the password")]

        try await withStubCore(routes) { _, client in
            do {
                _ = try await client.addAccount(.init())
                Issue.record("expected the add to fail")
            } catch {
                #expect(AddAccountProblem(error) == expected)
            }
        }
    }
}
