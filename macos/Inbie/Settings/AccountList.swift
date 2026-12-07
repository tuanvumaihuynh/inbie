import InbieKit
import SwiftUI

/// Settings → Accounts: each account with how its sync goes, opening its page.
struct AccountList: View {
    let model: AccountsModel
    let navigation: SettingsNavigation

    var body: some View {
        Form {
            Section {
                SettingsPaneHeader(
                    title: SettingsPane.accounts.title,
                    description: "IMAP accounts, sync status, and sign-in credentials."
                ) {
                    SettingsTile(symbol: SettingsPane.accounts.symbol, color: SettingsPane.accounts.color, size: 28)
                } action: {
                    Button("Add Account…", action: model.startAdding)
                }
            }
            Section {
                if model.hasLoaded && model.accounts.isEmpty {
                    Text("Add an account to start syncing mail.")
                        .foregroundStyle(.secondary)
                }
                ForEach(model.accounts) { account in
                    // A tap, not a button around the row, so its Sign in again button stays its own.
                    AccountRow(account: account) {
                        model.signInAgain(account.id)
                    }
                    .onTapGesture {
                        navigation.openAccount(account.id)
                    }
                    .accessibilityAddTraits(.isButton)
                    .accessibilityAction {
                        navigation.openAccount(account.id)
                    }
                    .contextMenu {
                        if account.status == .authFailed {
                            Button("Sign in again…") {
                                model.signInAgain(account.id)
                            }
                        }
                        Button("Remove Account…") {
                            model.askToRemove(account.id)
                        }
                        .disabled(model.isRemoving)
                    }
                }
            } header: {
                Text("Connected Accounts")
            } footer: {
                VStack(alignment: .leading, spacing: 4) {
                    if let problem = model.loadProblem, !model.hasLoaded {
                        Text("Couldn’t read the accounts: \(problem)")
                    }
                    if let problem = model.removalFailure?.message {
                        Text("Couldn’t remove the account: \(problem)")
                    }
                }
                .foregroundStyle(.secondary)
                .textSelection(.enabled)
            }
        }
        .formStyle(.grouped)
    }
}
