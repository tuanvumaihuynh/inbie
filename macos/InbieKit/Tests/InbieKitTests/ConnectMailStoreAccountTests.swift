import Foundation
import InbieMail
import Testing

@testable import InbieKit

private let accountService = "/inbie.v1.AccountService/"

@Suite(.timeLimit(.minutes(1)))
struct ConnectMailStoreAccountTests {
    @Test
    func listsTheAccounts() async throws {
        let answer = Inbie_V1_ListAccountsResponse.with {
            $0.accounts = [
                .with {
                    $0.id = "1"
                    $0.email = "me@gmail.com"
                    $0.imapHost = "imap.gmail.com"
                    $0.status = .paused
                    $0.statusMessage = "Turn on IMAP in Gmail's settings."
                }
            ]
        }

        try await withMailStore([accountService + "ListAccounts": try ok(answer)]) { _, store, _ in
            let accounts = try await store.accounts()

            #expect(accounts.map(\.provider) == [.gmail])
            #expect(accounts.map(\.status) == [.paused])
            #expect(accounts.map(\.statusMessage) == ["Turn on IMAP in Gmail's settings."])
        }
    }

    @Test
    func findsTheServersOfAnAddress() async throws {
        let answer = Inbie_V1_DiscoverServersResponse.with {
            $0.imapHost = "imap.mail.me.com"
            $0.provider = .icloud
            $0.source = .preset
        }

        try await withMailStore([accountService + "DiscoverServers": try ok(answer)]) { server, store, _ in
            let found = try await store.discoverServers(for: " me@icloud.com ")

            #expect(found.provider == .iCloud)
            #expect(found.source == .preset)
            let request: Inbie_V1_DiscoverServersRequest = try sent(to: accountService + "DiscoverServers", of: server)
            #expect(request.email == "me@icloud.com")
        }
    }

    @Test(arguments: [
        ("not_found", MailStoreError.serversNotFound("No servers for selfhosted.org")),
        ("failed_precondition", .signInNotSupported("No servers for selfhosted.org")),
    ])
    func saysWhyNoServersWereFound(code: String, error: MailStoreError) async throws {
        let routes = [accountService + "DiscoverServers": failure(code, "No servers for selfhosted.org")]

        try await withMailStore(routes) { _, store, _ in
            await #expect(throws: error) {
                try await store.discoverServers(for: "me@selfhosted.org")
            }
            #expect(error.localizedDescription == "No servers for selfhosted.org")
        }
    }

    @Test
    func addsAnAccountWithOnlyItsAddressAndPassword() async throws {
        let answer = Inbie_V1_AddAccountResponse.with {
            $0.account = .with {
                $0.id = "3"
                $0.email = "me@studio.dev"
                $0.status = .syncing
            }
        }

        try await withMailStore([accountService + "AddAccount": try ok(answer)]) { server, store, _ in
            let added = try await store.addAccount(NewAccount(email: "me@studio.dev", password: "secret"))

            #expect(added.id == "3")
            #expect(added.status == .syncing)
            let request: Inbie_V1_AddAccountRequest = try sent(to: accountService + "AddAccount", of: server)
            #expect(request.email == "me@studio.dev")
            #expect(request.password == "secret")
            #expect(request.imapHost.isEmpty)
        }
    }

    @Test
    func aRefusedLoginKeepsTheServersWords() async throws {
        let message = "Google refused the password. Use an App Password, not your Google password."
        let routes = [
            accountService + "AddAccount": failure("invalid_argument", message),
            accountService + "UpdateAccountPassword": failure("invalid_argument", message),
        ]

        try await withMailStore(routes) { _, store, _ in
            await #expect(throws: MailStoreError.loginRefused(message)) {
                try await store.addAccount(NewAccount(email: "me@gmail.com", password: "secret"))
            }
            await #expect(throws: MailStoreError.loginRefused(message)) {
                try await store.updatePassword("secret", forAccount: "1")
            }
        }
    }

    @Test
    func signsInAgain() async throws {
        let answer = Inbie_V1_UpdateAccountPasswordResponse.with {
            $0.account = .with {
                $0.id = "1"
                $0.status = .syncing
            }
        }

        try await withMailStore([accountService + "UpdateAccountPassword": try ok(answer)]) { server, store, _ in
            let account = try await store.updatePassword("new secret", forAccount: "1")

            #expect(account.status == .syncing)
            let request: Inbie_V1_UpdateAccountPasswordRequest = try sent(
                to: accountService + "UpdateAccountPassword", of: server)
            #expect(request.id == "1")
            #expect(request.password == "new secret")
        }
    }

    @Test
    func removesAnAccount() async throws {
        try await withMailStore([accountService + "RemoveAccount": try ok(Inbie_V1_RemoveAccountResponse())]) {
            server, store, _ in
            try await store.removeAccount(id: "1")

            let request: Inbie_V1_RemoveAccountRequest = try sent(to: accountService + "RemoveAccount", of: server)
            #expect(request.id == "1")
        }
    }

    @Test
    func tellsAboutAnAccountsNewStatus() async throws {
        let events = [
            Inbie_V1_StreamEventsResponse.with { $0.threadsChanged = .with { $0.threadIds = ["7"] } },
            .with {
                $0.accountStatusChanged = .with {
                    $0.accountID = "1"
                    $0.status = .authFailed
                    $0.statusMessage = "The server refused the password."
                }
            },
        ]

        try await withMailStore(["/inbie.v1.EventService/StreamEvents": try streamOf(events)]) { _, store, _ in
            var changes = store.accountStatusChanges().makeAsyncIterator()

            let change = await changes.next(isolation: #isolation)

            #expect(
                change
                    == AccountStatusChange(
                        accountID: "1", status: .authFailed, message: "The server refused the password."))
        }
    }

    @Test
    func theClientPassesTheStatusEventOn() async throws {
        let event = Inbie_V1_StreamEventsResponse.with {
            $0.accountStatusChanged = .with {
                $0.accountID = "2"
                $0.status = .ok
            }
        }

        try await withStubCore(["/inbie.v1.EventService/StreamEvents": try streamOf([event])]) { _, client in
            var events = client.events().makeAsyncIterator()

            let first = await events.next(isolation: #isolation)

            #expect(first == .accountStatusChanged(event.accountStatusChanged))
        }
    }
}
