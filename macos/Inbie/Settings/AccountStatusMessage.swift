import InbieMail
import SwiftUI

/// What went wrong with an account's sync, in the core's words.
struct AccountStatusMessage: View {
    let account: Account

    var body: some View {
        if let message = account.statusMessage, !message.isEmpty {
            // Verbatim: a localized string would turn a host into a link.
            Text(verbatim: message)
                .font(.callout)
                .foregroundStyle(account.status == .authFailed ? AnyShapeStyle(.red) : AnyShapeStyle(.secondary))
                .textSelection(.enabled)
                .fixedSize(horizontal: false, vertical: true)
        }
    }
}
