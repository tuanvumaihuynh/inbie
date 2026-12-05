import InbieKit
import SwiftUI

struct AccountSettings: View {
    @Bindable var model: AccountsModel

    var body: some View {
        Form {
            Section {
                AccountList(model: model)
            } footer: {
                AccountsFooter(model: model)
            }
        }
        .formStyle(.grouped)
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
            await model.remove(account)
        }
    }
}
