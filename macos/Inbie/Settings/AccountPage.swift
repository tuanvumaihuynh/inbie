import InbieKit
import SwiftUI

/// One account: how its sync goes, the servers it talks to, and the button that removes it.
struct AccountPage: View {
    let model: AccountsModel
    let account: Inbie_V1_Account

    var body: some View {
        Form {
            Section {
                AccountValueRow(title: "Status", value: model.status(of: account))
                AccountValueRow(title: "Incoming Mail", value: account.incomingServerText)
                AccountValueRow(title: "Outgoing Mail", value: account.outgoingServerText)
                AccountValueRow(title: "User Name", value: account.username.isEmpty ? account.email : account.username)
            } footer: {
                HStack(alignment: .firstTextBaseline, spacing: 12) {
                    VStack(alignment: .leading) {
                        if let failure = model.removalFailure, failure.accountID == account.id {
                            Text("Couldn’t remove the account: \(failure.message)")
                                .foregroundStyle(.secondary)
                                .textSelection(.enabled)
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    Button("Remove Account…", role: .destructive) {
                        model.askToRemove(account.id)
                    }
                    .disabled(model.isRemoving)
                }
            }
        }
        .formStyle(.grouped)
    }
}
