import InbieKit
import Observation

/// The accounts of the core, for the Accounts pane.
@MainActor
@Observable
final class AccountsModel {
    private(set) var accounts: [Inbie_V1_Account] = []
    private(set) var hasLoaded = false
    private(set) var loadProblem: String?
    private(set) var removalFailure: (accountID: String, message: String)?
    private(set) var isRemoving = false
    var addition: AccountAddition?
    var isConfirmingRemoval = false
    private(set) var removalCandidate: Inbie_V1_Account?

    private var progress: [String: Inbie_V1_SyncProgress] = [:]
    @ObservationIgnored private let client: CoreClient
    @ObservationIgnored private let didChangeAccounts: () -> Void

    init(client: CoreClient, didChangeAccounts: @escaping () -> Void) {
        self.client = client
        self.didChangeAccounts = didChangeAccounts
    }

    var accountIDs: [String] {
        accounts.map(\.id)
    }

    func account(id: String) -> Inbie_V1_Account? {
        accounts.first { $0.id == id }
    }

    func status(of account: Inbie_V1_Account) -> String {
        account.statusText(progress[account.id])
    }

    /// Reads the accounts, and follows their sync for as long as the pane shows.
    func follow() async {
        await refresh()
        for await event in client.events() {
            switch event {
            case .syncProgress(let latest):
                let isFirst = progress.updateValue(latest, forKey: latest.accountID) == nil
                // Another client of the core may have added the account.
                if isFirst && !accounts.contains(where: { $0.id == latest.accountID }) {
                    await refresh()
                }
            case .configLoaded:
                // The first event of each connection: the core answers again.
                await refresh()
            case .disconnected:
                progress = [:]
            case .threadsChanged, .outboxChanged, .accountStatusChanged:
                break
            }
        }
    }

    func startAdding() {
        addition = AccountAddition()
    }

    /// Returns whether the account was added.
    func add(_ addition: AccountAddition) async -> Bool {
        guard !addition.isSigningIn, let request = addition.draft.request else {
            return false
        }
        addition.isSigningIn = true
        addition.problem = nil
        defer { addition.isSigningIn = false }
        do {
            _ = try await client.addAccount(request)
        } catch {
            if Task.isCancelled {
                // The core may have saved the account before the cancel reached it.
                Task {
                    await reloadAfterChange()
                }
            } else {
                addition.problem = AddAccountProblem(error)
            }
            return false
        }
        await reloadAfterChange()
        return true
    }

    func askToRemove(_ id: String) {
        guard !isRemoving, let account = account(id: id) else {
            return
        }
        removalCandidate = account
        isConfirmingRemoval = true
    }

    /// Returns whether the account was removed.
    func remove(_ account: Inbie_V1_Account) async -> Bool {
        isRemoving = true
        defer { isRemoving = false }
        removalFailure = nil
        do {
            try await client.removeAccount(id: account.id)
        } catch {
            coreLogger.error("remove an account: \(error.localizedDescription, privacy: .public)")
            removalFailure = (account.id, error.localizedDescription)
        }
        await reloadAfterChange()
        return removalFailure == nil
    }

    private func reloadAfterChange() async {
        await refresh()
        didChangeAccounts()
    }

    private func refresh() async {
        do {
            let latest = try await client.accounts()
            accounts = latest
            hasLoaded = true
            loadProblem = nil
        } catch {
            // Leaving the pane cancels the read, which is no problem to show.
            if !Task.isCancelled {
                coreLogger.error("list the accounts: \(error.localizedDescription, privacy: .public)")
                loadProblem = error.localizedDescription
            }
        }
    }
}
