import SwiftUI

/// What there is to say about the list, beside the button that adds an account.
struct AccountsFooter: View {
    let model: AccountsModel

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 12) {
            VStack(alignment: .leading, spacing: 4) {
                if model.hasLoaded && model.accounts.isEmpty {
                    Text("Add an account to start syncing mail.")
                }
                if let problem = model.loadProblem {
                    Text("Couldn’t read the accounts: \(problem)")
                        .textSelection(.enabled)
                }
                if let problem = model.removalFailure?.message {
                    Text("Couldn’t remove the account: \(problem)")
                        .textSelection(.enabled)
                }
            }
            .foregroundStyle(.secondary)
            .frame(maxWidth: .infinity, alignment: .leading)
            Button("Add Account…", action: model.startAdding)
        }
    }
}
