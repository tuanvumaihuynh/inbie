import Foundation
import InbieMail
import Observation

/// The Add Account sheet: the email address and password first, then the servers the core finds, or
/// the ones the person types in when it finds none, then the sign-in.
@MainActor
@Observable
public final class AccountAddition: Identifiable {
    public enum Phase: Sendable, Equatable {
        case editing
        /// The core looks for the address's servers.
        case lookingUp
        /// The core logs in to both servers.
        case signingIn
        case added(Account)
    }

    public var email = "" {
        didSet {
            if email != oldValue {
                emailDidChange(from: oldValue)
            }
        }
    }
    public var password = "" {
        didSet {
            if password != oldValue {
                passwordProblem = nil
                problem = nil
            }
        }
    }
    /// The servers to type in, once the core found none for the address.
    public var manualServers: ManualServers? {
        didSet {
            problem = nil
        }
    }
    public private(set) var phase = Phase.editing
    /// The servers the core found for the address.
    public private(set) var discovery: ServerDiscovery?
    /// Why the address can't be added, in the core's words, such as a Microsoft account.
    public private(set) var emailProblem: String?
    /// Why a server refused the password, in the core's words.
    public private(set) var passwordProblem: String?
    /// Any other reason the account was not added.
    public private(set) var problem: String?

    @ObservationIgnored private let store: any MailStore
    // Grows when the address changes, so a lookup for an earlier one is dropped.
    @ObservationIgnored private var generation = 0

    public init(store: any MailStore) {
        self.store = store
    }

    /// The part after the at sign, or nil until the address has something on both sides of its one
    /// at sign.
    public var domain: String? {
        Self.domain(of: trimmedEmail)
    }

    /// Who runs the servers, once the lookup or the address says so. Gmail and iCloud need an app
    /// password.
    public var provider: MailProvider? {
        discovery?.provider ?? domain.flatMap(MailProvider.known(forDomain:))
    }

    public var isBusy: Bool {
        phase == .lookingUp || phase == .signingIn
    }

    /// What the sheet says under the address while the servers are typed in.
    public var serversNotFoundNote: String? {
        guard manualServers != nil, let domain else {
            return nil
        }
        return "Inbie couldn’t find the mail servers for \(domain). Enter them yourself."
    }

    public var canSubmit: Bool {
        guard !isBusy, domain != nil, emailProblem == nil, !submittedPassword.isEmpty else {
            return false
        }
        if let manualServers {
            return manualServers.servers != nil
        }
        return true
    }

    /// Looks for the address's servers, when the address is complete and no lookup has answered yet.
    /// The sheet calls it when the person leaves the Email field.
    public func lookUp() async {
        guard phase == .editing, domain != nil, discovery == nil, manualServers == nil, emailProblem == nil else {
            return
        }
        _ = await discover()
    }

    /// Finds the servers unless they are known or typed in, then adds the account. Returns the account
    /// once the core added it.
    @discardableResult
    public func submit() async -> Account? {
        guard canSubmit else {
            return nil
        }
        problem = nil
        passwordProblem = nil
        if manualServers == nil && discovery == nil {
            guard await discover() else {
                return nil
            }
        }
        phase = .signingIn
        // Typed-in servers go along; found ones the core finds again, with the provider it knows.
        let account = NewAccount(email: trimmedEmail, password: submittedPassword, servers: manualServers?.servers)
        do {
            let added = try await store.addAccount(account)
            phase = .added(added)
            return added
        } catch {
            phase = .editing
            if !Task.isCancelled {
                place(error)
            }
            return nil
        }
    }

    private var trimmedEmail: String {
        email.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var submittedPassword: String {
        // Google shows an App Password in groups of four, and the spaces are not part of it.
        provider == .gmail
            ? password.filter { !$0.isWhitespace } : password.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    /// Returns whether servers were found for the address as it still is.
    private func discover() async -> Bool {
        generation += 1
        let current = generation
        phase = .lookingUp
        do {
            let found = try await store.discoverServers(for: trimmedEmail)
            guard current == generation else {
                return false
            }
            phase = .editing
            discovery = found
            return true
        } catch {
            guard current == generation else {
                return false
            }
            phase = .editing
            if !Task.isCancelled {
                place(error)
            }
            return false
        }
    }

    private func place(_ error: any Error) {
        switch error as? MailStoreError {
        case .loginRefused(let message):
            passwordProblem = message
        case .signInNotSupported(let message), .rejected(let message):
            emailProblem = message
        case .serversNotFound:
            manualServers = manualServers ?? ManualServers()
        default:
            problem = error.localizedDescription
        }
    }

    private func emailDidChange(from oldValue: String) {
        generation += 1
        if phase == .lookingUp {
            phase = .editing
        }
        discovery = nil
        emailProblem = nil
        problem = nil
        // Servers typed in for the same domain stay while a typo before the at sign is fixed.
        if domain != Self.domain(of: oldValue.trimmingCharacters(in: .whitespacesAndNewlines)) {
            manualServers = nil
        }
    }

    private static func domain(of email: String) -> String? {
        let parts = email.split(separator: "@", omittingEmptySubsequences: false)
        guard parts.count == 2, !parts[0].isEmpty, parts[1].contains("."), !parts[1].hasSuffix(".") else {
            return nil
        }
        return parts[1].lowercased()
    }
}
