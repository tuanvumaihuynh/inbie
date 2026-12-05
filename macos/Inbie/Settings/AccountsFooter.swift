import SwiftUI

struct AccountsFooter: View {
    let model: AccountsModel

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            if model.hasLoaded && model.accounts.isEmpty {
                Text("Add an account to start syncing mail.")
            }
            if let problem = model.loadProblem {
                Text("Couldn’t read the accounts: \(problem)")
                    .textSelection(.enabled)
            }
            if let problem = model.removalProblem {
                Text("Couldn’t remove the account: \(problem)")
                    .textSelection(.enabled)
            }
        }
        .foregroundStyle(.secondary)
    }
}
