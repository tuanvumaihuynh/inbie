import InbieMail
import InbieMailMock
import Testing

@testable import InbieKit

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct AccountAdditionTests {
    @Test
    func waitsForAnAddressAndPassword() {
        let addition = AccountAddition(store: MockMailStore())
        #expect(!addition.canSubmit)

        addition.email = "me@gmail"
        addition.password = "secret"
        #expect(!addition.canSubmit)

        addition.email = "me@gmail.com"
        #expect(addition.canSubmit)

        addition.password = "   "
        #expect(!addition.canSubmit)
    }

    @Test(arguments: [
        ("me@gmail.com", MailProvider.gmail),
        ("me@icloud.com", .iCloud),
        ("me@me.com", .iCloud),
    ])
    func knowsWhichProviderNeedsAnAppPasswordBeforeTheLookup(email: String, provider: MailProvider) {
        let addition = AccountAddition(store: MockMailStore())

        addition.email = email

        #expect(addition.provider == provider)
    }

    @Test
    func showsTheLookupWhileTheCoreLooksForServers() async throws {
        let addition = AccountAddition(store: MockMailStore(signInDelay: .milliseconds(300)))
        addition.email = "me@studio.dev"

        let lookup = Task { await addition.lookUp() }

        #expect(try await eventually { addition.phase == .lookingUp })
        #expect(addition.isBusy)
        #expect(!addition.canSubmit)
        await lookup.value
        #expect(addition.phase == .editing)
        #expect(addition.discovery?.incoming.host == "imap.studio.dev")
        #expect(addition.manualServers == nil)
    }

    @Test
    func addsAnAccountAtFoundServers() async throws {
        let store = MockMailStore()
        let addition = AccountAddition(store: store)
        addition.email = " me@gmail.com "
        addition.password = "abcd efgh ijkl mnop"

        let added = try #require(await addition.submit())

        #expect(added.email == "me@gmail.com")
        #expect(added.provider == .gmail)
        #expect(added.status == .syncing)
        #expect(addition.phase == .added(added))
        #expect(addition.discovery?.provider == .gmail)
        #expect(try await store.accounts().contains { $0.id == added.id })
    }

    @Test
    func asksForTheServersWhenNoneAreFound() async throws {
        let addition = AccountAddition(store: MockMailStore())
        addition.email = "me@selfhosted.org"
        addition.password = "mail-secret-42"

        #expect(await addition.submit() == nil)

        let servers = try #require(addition.manualServers)
        #expect(servers.servers == nil)
        #expect(servers.summary == "IMAP 993 TLS · SMTP 465 TLS")
        #expect(
            addition.serversNotFoundNote
                == "Inbie couldn’t find the mail servers for selfhosted.org. Enter them yourself.")
        #expect(addition.emailProblem == nil)
        #expect(addition.phase == .editing)
        #expect(!addition.canSubmit)

        addition.manualServers?.incoming.host = "imap.selfhosted.org"
        addition.manualServers?.outgoing.host = "smtp.selfhosted.org"
        addition.manualServers?.outgoing.security = .startTLS
        #expect(addition.manualServers?.summary == "IMAP 993 TLS · SMTP 587 STARTTLS")
        #expect(addition.canSubmit)

        let added = try #require(await addition.submit())

        #expect(added.incoming == MailServer(host: "imap.selfhosted.org", port: 993, security: .tls))
        #expect(added.outgoing == MailServer(host: "smtp.selfhosted.org", port: 587, security: .startTLS))
        #expect(added.username == "me@selfhosted.org")
    }

    @Test
    func keepsTypedServersWhileTheSameDomainIsFixed() async {
        let addition = AccountAddition(store: MockMailStore())
        addition.email = "me@selfhosted.org"
        await addition.lookUp()
        addition.manualServers?.incoming.host = "imap.selfhosted.org"

        addition.email = "me2@selfhosted.org"
        #expect(addition.manualServers?.incoming.host == "imap.selfhosted.org")

        addition.email = "me2@example.org"
        #expect(addition.manualServers == nil)
    }

    @Test
    func refusesAMicrosoftAccountUnderTheAddress() async {
        let addition = AccountAddition(store: MockMailStore())
        addition.email = "me@outlook.com"
        addition.password = "secret"

        #expect(await addition.submit() == nil)

        #expect(addition.emailProblem == "This account needs Sign in with Microsoft, which Inbie doesn’t support yet.")
        #expect(addition.manualServers == nil)
        #expect(!addition.canSubmit)

        addition.email = "me@gmail.com"
        #expect(addition.emailProblem == nil)
        #expect(addition.canSubmit)
    }

    @Test
    func placesARefusedPasswordUnderThePassword() async throws {
        let addition = AccountAddition(store: MockMailStore())
        addition.email = "me@gmail.com"
        addition.password = "wrong"

        #expect(await addition.submit() == nil)

        #expect(
            addition.passwordProblem == "Google refused the password. Use an App Password, not your Google password.")
        #expect(addition.emailProblem == nil)
        #expect(addition.phase == .editing)

        addition.password = "abcd efgh ijkl mnop"
        #expect(addition.passwordProblem == nil)
        #expect(try #require(await addition.submit()).email == "me@gmail.com")
    }

    @Test
    func placesAnAddressAlreadyAddedUnderTheAddress() async {
        let addition = AccountAddition(store: MockMailStore())
        addition.email = "john@example.com"
        addition.password = "secret"

        #expect(await addition.submit() == nil)

        #expect(addition.emailProblem == "john@example.com is already added.")
    }

    @Test
    func dropsTheLookupOfAnEarlierAddress() async throws {
        let addition = AccountAddition(store: MockMailStore(signInDelay: .milliseconds(300)))
        addition.email = "me@outlook.com"
        let lookup = Task { await addition.lookUp() }
        #expect(try await eventually { addition.phase == .lookingUp })

        addition.email = "me@gmail.com"
        await lookup.value

        #expect(addition.phase == .editing)
        #expect(addition.emailProblem == nil)
        #expect(addition.discovery == nil)
    }
}
