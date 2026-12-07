import InbieMail
import InbieMailMock
import Testing

@testable import InbieKit

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct PasswordUpdateTests {
    @Test
    func signsInAgainAndResumesTheSync() async throws {
        let store = MockMailStore()
        await store.setStatus(.authFailed, message: "Google refused the password.", ofAccount: "1")
        let account = try #require(try await store.accounts().first { $0.id == "1" })
        let update = PasswordUpdate(account: account, store: store)
        #expect(!update.canSubmit)

        update.password = "abcd efgh ijkl mnop"
        let updated = try #require(await update.submit())

        #expect(updated.status == .ok)
        #expect(updated.statusMessage == nil)
        #expect(update.problem == nil)
        #expect(!update.isSigningIn)
    }

    @Test
    func saysWhyTheServerRefusedThePassword() async throws {
        let store = MockMailStore()
        let account = try #require(try await store.accounts().first { $0.id == "1" })
        let update = PasswordUpdate(account: account, store: store)
        update.password = "wrong"

        #expect(await update.submit() == nil)

        #expect(update.problem == "Google refused the password. Use an App Password, not your Google password.")
        update.password = "wrong again"
        #expect(update.problem == nil)
    }

    @Test
    func isBusyWhileTheCoreSignsIn() async throws {
        let store = MockMailStore(signInDelay: .milliseconds(300))
        let account = try #require(try await store.accounts().first)
        let update = PasswordUpdate(account: account, store: store)
        update.password = "secret"

        let signIn = Task { await update.submit() }

        #expect(try await eventually { update.isSigningIn })
        #expect(!update.canSubmit)
        #expect(await signIn.value != nil)
    }
}
