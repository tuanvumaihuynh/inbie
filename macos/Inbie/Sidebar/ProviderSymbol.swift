import InbieMail
import SwiftUI

/// Who runs the account's servers, beside its address.
struct ProviderSymbol: View {
    let provider: MailProvider

    var body: some View {
        Image(systemName: symbol)
            .foregroundStyle(tint)
            .accessibilityLabel(provider.name)
    }

    private var symbol: String {
        switch provider {
        case .gmail: "envelope.fill"
        case .iCloud: "icloud.fill"
        case .other: "at"
        }
    }

    private var tint: Color {
        switch provider {
        case .gmail: .red
        case .iCloud: .blue
        case .other: .secondary
        }
    }
}
