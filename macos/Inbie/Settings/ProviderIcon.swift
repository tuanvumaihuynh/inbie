import InbieMail
import SwiftUI

/// Who runs an account's servers, on a rounded square like the panes' tiles.
struct ProviderIcon: View {
    let provider: MailProvider
    var size: CGFloat = 22

    var body: some View {
        content
            .frame(width: size, height: size)
            .accessibilityLabel(provider.title)
    }

    @ViewBuilder
    private var content: some View {
        let shape = RoundedRectangle(cornerRadius: size * 0.27, style: .continuous)
        switch provider {
        case .gmail:
            // Gmail's own mark, on white as Google shows it.
            Image("Gmail")
                .resizable()
                .scaledToFit()
                .frame(width: size * 0.64, height: size * 0.64)
                .frame(width: size, height: size)
                .background(.white, in: shape)
                .overlay(shape.strokeBorder(.separator))
        case .iCloud:
            Image(systemName: "icloud.fill")
                .font(.system(size: size * 0.5, weight: .semibold))
                .foregroundStyle(.white)
                .frame(width: size, height: size)
                .background(Color.cyan.gradient, in: shape)
        case .other:
            Image(systemName: "envelope.fill")
                .font(.system(size: size * 0.5, weight: .semibold))
                .foregroundStyle(.white)
                .frame(width: size, height: size)
                .background(Color.indigo.gradient, in: shape)
        }
    }
}

extension MailProvider {
    /// The provider as Settings names it.
    var title: String {
        switch self {
        case .gmail: "Gmail"
        case .iCloud: "iCloud Mail"
        case .other: "IMAP"
        }
    }
}
