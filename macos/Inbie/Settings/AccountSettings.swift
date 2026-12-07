import InbieKit
import InbieMail
import SwiftUI

/// The Accounts pane: the list of accounts, or the page of one of them.
struct AccountSettings: View {
    @Bindable var model: AccountsModel
    let navigation: SettingsNavigation

    var body: some View {
        ZStack {
            if case .account(let id) = navigation.history.current, let account = model.account(id: id) {
                AccountPage(model: model, account: account)
            } else {
                AccountList(model: model, navigation: navigation)
            }
        }
        .overlay(alignment: .bottom) {
            if let notice = model.notice {
                ToastCapsule(text: notice.text)
                    .padding(.bottom, 20)
                    .task(id: notice.id) {
                        await model.expireNotice(notice.id)
                    }
            }
        }
        .animation(.easeInOut(duration: 0.2), value: model.notice)
        .sheet(item: $model.addition) { addition in
            AddAccountSheet(addition: addition) { account in
                model.addition = nil
                model.didAdd(account)
            }
        }
        .sheet(item: $model.passwordUpdate) { update in
            SignInAgainSheet(update: update) { account in
                model.passwordUpdate = nil
                model.didUpdatePassword(of: account)
            }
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

    private func remove(_ account: Account) {
        Task {
            if await model.remove(account) {
                navigation.forgetAccounts { $0 == account.id }
            }
        }
    }
}
