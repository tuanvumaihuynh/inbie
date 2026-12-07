import InbieMail
import InbieMailMock
import Testing

struct AccountTests {
    @Test
    func holdsAGmailAndAnIMAPAccount() async throws {
        let accounts = try await makeStore().accounts()

        #expect(accounts.map(\.provider) == [.gmail, .other])
        #expect(accounts.allSatisfy { $0.status == .ok })
    }

    @Test(arguments: [
        ("me@gmail.com", MailProvider.gmail, ServerDiscovery.Source.preset),
        ("me@icloud.com", .iCloud, .preset),
        ("me@studio.dev", .other, .autoconfig),
    ])
    func findsServers(email: String, provider: MailProvider, source: ServerDiscovery.Source) async throws {
        let found = try await makeStore().discoverServers(for: email)

        #expect(found.provider == provider)
        #expect(found.source == source)
    }

    @Test
    func saysWhyNoServersWereFound() async throws {
        let store = makeStore()

        await #expect(throws: MailStoreError.self) {
            try await store.discoverServers(for: "me@selfhosted.org")
        }
        do {
            _ = try await store.discoverServers(for: "me@outlook.com")
            Issue.record("expected an error")
        } catch let error as MailStoreError {
            guard case .signInNotSupported = error else {
                Issue.record("unexpected \(error)")
                return
            }
        }
    }

    @Test
    func addsAnAccountAndFollowsItsStatus() async throws {
        let store = MockMailStore(now: referenceDate)
        var changes = store.accountStatusChanges().makeAsyncIterator()
        #expect(await changes.next()?.accountID == "1")
        #expect(await changes.next()?.accountID == "2")

        let added = try await store.addAccount(NewAccount(email: "me@studio.dev", password: "secret"))

        #expect(added.id == "3")
        #expect(added.incoming.host == "imap.studio.dev")
        #expect(await changes.next() == AccountStatusChange(accountID: "3", status: .syncing))
        #expect(try await store.mailboxes().contains { $0.accountID == "3" && $0.role == .inbox })
        #expect(try await store.identities().contains { $0.address == "me@studio.dev" })
    }

    @Test
    func refusesAWrongPasswordInTheServersWords() async throws {
        let store = makeStore()

        await #expect(
            throws: MailStoreError.loginRefused(
                "Google refused the password. Use an App Password, not your Google password.")
        ) {
            try await store.addAccount(NewAccount(email: "me@gmail.com", password: "wrong"))
        }
    }

    @Test
    func signingInAgainClearsTheProblem() async throws {
        let store = MockMailStore(now: referenceDate)
        await store.setStatus(.authFailed, message: "The server refused the password.", ofAccount: "2")
        #expect(try await store.accounts().last?.status == .authFailed)

        let account = try await store.updatePassword("new secret", forAccount: "2")

        #expect(account.status == .ok)
        #expect(account.statusMessage == nil)
    }

    @Test
    func removesAnAccountWithItsMail() async throws {
        let store = makeStore()

        try await store.removeAccount(id: "2")

        #expect(try await store.accounts().map(\.id) == ["1"])
        #expect(try await store.threadIDs(.space("work")).isEmpty)
        #expect(try await store.mailboxes().allSatisfy { $0.accountID == "1" })
    }
}
