import InbieKit
import SwiftUI

/// The Accounts pane: the list of accounts, or the page of one of them.
struct AccountSettings: View {
    @Bindable var model: AccountsModel
    let navigation: SettingsNavigation

    var body: some View {
        // Not a Group, which would restart the task on every move between the list and a page.
        ZStack {
            if case .account(let id) = navigation.history.current, let account = model.account(id: id) {
                AccountPage(model: model, account: account)
            } else {
                AccountList(model: model, navigation: navigation)
            }
        }
        .task {
            await model.follow()
        }
        .sheet(item: $model.addition) { addition in
            AddAccountSheet(model: model, addition: addition)
        }
        .confirmationDialog(
            "Remove “\(model.removalCandidate?.email ?? "")”?",
            isPresented: $model.isConfirmingRemoval,
            presenting: model.removalCandidate
        ) { account in
            Button("Remove", role: .destructive) {
                remove(account)
            }
            Button("Cancel", role: .cancel) {}
        } message: { _ in
            Text("Inbie deletes this account’s mail and password from this Mac. Nothing changes on the server.")
        }
    }

    private func remove(_ account: Inbie_V1_Account) {
        Task {
            if await model.remove(account) {
                navigation.forgetAccounts { $0 == account.id }
            }
        }
    }
}
