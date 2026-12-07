import InbieKit
import InbieMail
import Observation

/// The accounts and how each one's sync goes, for Settings → Accounts and for adding the first one.
@MainActor
@Observable
final class AccountsModel {
    private(set) var accounts: [Account] = []
    private(set) var hasLoaded = false
    private(set) var loadProblem: String?
    private(set) var removalFailure: (accountID: Account.ID, message: String)?
    private(set) var isRemoving = false
    var isConfirmingRemoval = false
    private(set) var removalCandidate: Account?
    /// Add Account over the Settings window.
    var addition: AccountAddition?
    /// Add Account over the main window: by itself while there is no account, or from the menu.
    var windowAddition: AccountAddition?
    /// Sign in again, over the Settings window.
    var passwordUpdate: PasswordUpdate?
    /// What Settings says for a moment, such as a password that now works.
    private(set) var notice: Toast?

    @ObservationIgnored let store: any MailStore
    @ObservationIgnored private let didChangeAccounts: () -> Void
    // Add Account opens by itself once a launch, on the first answer that lists no account.
    @ObservationIgnored private var hasOfferedFirstAccount = false
    @ObservationIgnored private var following: [Task<Void, Never>] = []

    init(store: any MailStore, didChangeAccounts: @escaping () -> Void = {}) {
        self.store = store
        self.didChangeAccounts = didChangeAccounts
    }

    var accountIDs: [Account.ID] {
        accounts.map(\.id)
    }

    func account(id: Account.ID) -> Account? {
        accounts.first { $0.id == id }
    }

    /// Reads the accounts, then follows their statuses and changes for as long as the app runs.
    func start() {
        guard following.isEmpty else {
            return
        }
        following = [
            Task { [weak self] in
                await self?.refresh()
            },
            Task { [weak self, store] in
                for await change in store.accountStatusChanges() {
                    await self?.apply(change)
                }
            },
            Task { [weak self, store] in
                // A change also comes when the core answers again, and when another client of the core
                // added or removed an account.
                for await _ in store.changes() {
                    await self?.refresh()
                }
            },
        ]
    }

    func startAdding() {
        addition = AccountAddition(store: store)
    }

    func startAddingInWindow() {
        windowAddition = windowAddition ?? AccountAddition(store: store)
    }

    /// Takes in an account the sheet added, at once, before the core's change arrives.
    func didAdd(_ account: Account) {
        if !accounts.contains(where: { $0.id == account.id }) {
            accounts.append(account)
        }
        didChangeAccounts()
    }

    func signInAgain(_ id: Account.ID) {
        if let account = account(id: id) {
            passwordUpdate = PasswordUpdate(account: account, store: store)
        }
    }

    func didUpdatePassword(of account: Account) {
        replace(account)
        notice = Toast(text: "Updated password for \(account.email) — syncing resumed", canUndo: false)
    }

    func expireNotice(_ id: Toast.ID) async {
        try? await Task.sleep(for: .seconds(4))
        if notice?.id == id {
            notice = nil
        }
    }

    func askToRemove(_ id: Account.ID) {
        guard !isRemoving, let account = account(id: id) else {
            return
        }
        removalCandidate = account
        isConfirmingRemoval = true
    }

    /// Returns whether the account was removed.
    func remove(_ account: Account) async -> Bool {
        isRemoving = true
        defer { isRemoving = false }
        removalFailure = nil
        do {
            try await store.removeAccount(id: account.id)
        } catch {
            coreLogger.error("remove an account: \(error.localizedDescription, privacy: .public)")
            removalFailure = (account.id, error.localizedDescription)
        }
        await refresh()
        didChangeAccounts()
        return removalFailure == nil
    }

    private func apply(_ change: AccountStatusChange) async {
        guard let index = accounts.firstIndex(where: { $0.id == change.accountID }) else {
            // An account added since the last read.
            await refresh()
            return
        }
        accounts[index].status = change.status
        accounts[index].statusMessage = change.message
    }

    private func replace(_ account: Account) {
        if let index = accounts.firstIndex(where: { $0.id == account.id }) {
            accounts[index] = account
        }
    }

    private func refresh() async {
        do {
            let latest = try await store.accounts()
            let idsChanged = Set(latest.map(\.id)) != Set(accounts.map(\.id))
            accounts = latest
            hasLoaded = true
            loadProblem = nil
            offerFirstAccountIfNeeded()
            if idsChanged {
                didChangeAccounts()
            }
        } catch {
            // The core may not answer yet; its first answer comes as a change.
            if !Task.isCancelled {
                coreLogger.error("list the accounts: \(error.localizedDescription, privacy: .public)")
                loadProblem = error.localizedDescription
            }
        }
    }

    private func offerFirstAccountIfNeeded() {
        guard !hasOfferedFirstAccount else {
            return
        }
        hasOfferedFirstAccount = true
        if accounts.isEmpty {
            startAddingInWindow()
        }
    }
}
