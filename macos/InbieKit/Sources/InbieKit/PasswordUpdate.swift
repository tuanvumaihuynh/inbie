import Foundation
import InbieMail
import Observation

/// Sign in again: a new password for an account whose server refused the old one.
@MainActor
@Observable
public final class PasswordUpdate: Identifiable {
    public let account: Account
    public var password = "" {
        didSet {
            if password != oldValue {
                problem = nil
            }
        }
    }
    public private(set) var isSigningIn = false
    /// Why the password was not saved, such as a server that refused it, in the core's words.
    public private(set) var problem: String?

    @ObservationIgnored private let store: any MailStore

    public init(account: Account, store: any MailStore) {
        self.account = account
        self.store = store
    }

    public var canSubmit: Bool {
        !isSigningIn && !submittedPassword.isEmpty
    }

    /// Logs in with the new password; the core saves it only when the login works. Returns the
    /// account once it did.
    @discardableResult
    public func submit() async -> Account? {
        guard canSubmit else {
            return nil
        }
        isSigningIn = true
        problem = nil
        defer { isSigningIn = false }
        do {
            return try await store.updatePassword(submittedPassword, forAccount: account.id)
        } catch {
            if !Task.isCancelled {
                problem = error.localizedDescription
            }
            return nil
        }
    }

    private var submittedPassword: String {
        // Google shows an App Password in groups of four, and the spaces are not part of it.
        account.provider == .gmail
            ? password.filter { !$0.isWhitespace } : password.trimmingCharacters(in: .whitespacesAndNewlines)
    }
}
