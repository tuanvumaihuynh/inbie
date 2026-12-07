import InbieMail
import SwiftUI

/// An account in Settings → Accounts: its provider, address and status, and Sign in again when its
/// server refused the password.
struct AccountRow: View {
    let account: Account
    let signInAgain: () -> Void

    var body: some View {
        HStack(alignment: .center, spacing: 10) {
            ProviderIcon(provider: account.provider)
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 8) {
                    Text(verbatim: account.email)
                        .fontWeight(.medium)
                        .lineLimit(1)
                        .truncationMode(.middle)
                    AccountStatusLabel(status: account.status)
                }
                AccountStatusMessage(account: account)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            if account.status == .authFailed {
                Button("Sign in again", action: signInAgain)
            }
            Image(systemName: "chevron.right")
                .font(.callout.weight(.semibold))
                .foregroundStyle(.tertiary)
                .accessibilityHidden(true)
        }
        .padding(.vertical, 2)
        .contentShape(.rect)
    }
}
