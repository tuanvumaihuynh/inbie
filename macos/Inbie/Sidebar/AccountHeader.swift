import InbieMail
import SwiftUI

struct AccountHeader: View {
    let account: Account
    /// The unread total while the section is collapsed; zero shows none.
    let count: Int

    var body: some View {
        HStack(spacing: 6) {
            ProviderSymbol(provider: account.provider)
            Text(verbatim: account.email)
                .lineLimit(1)
                .truncationMode(.middle)
            Spacer(minLength: 4)
            if count > 0 {
                Text(count, format: .number)
                    .monospacedDigit()
                    .foregroundStyle(.secondary)
                    .accessibilityLabel("\(count) unread")
            }
        }
        .help(account.email)
    }
}
