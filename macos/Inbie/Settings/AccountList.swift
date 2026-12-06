import InbieKit
import SwiftUI

/// The accounts, each opening its page, with the button that adds one below them.
struct AccountList: View {
    let model: AccountsModel
    let navigation: SettingsNavigation

    var body: some View {
        Form {
            Section {
                if model.hasLoaded && model.accounts.isEmpty {
                    Text("No accounts")
                        .foregroundStyle(.secondary)
                }
                ForEach(model.accounts, id: \.id) { account in
                    Button {
                        navigation.openAccount(account.id)
                    } label: {
                        AccountRow(address: account.email, status: model.status(of: account))
                    }
                    .buttonStyle(.plain)
                    .contextMenu {
                        Button("Remove Account…") {
                            model.askToRemove(account.id)
                        }
                        .disabled(model.isRemoving)
                    }
                }
            } footer: {
                AccountsFooter(model: model)
            }
        }
        .formStyle(.grouped)
    }
}
