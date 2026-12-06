import SwiftUI

/// A white symbol on a colored rounded square, which marks a pane or an account.
struct SettingsTile: View {
    let symbol: String
    let color: Color

    private static let size: CGFloat = 22

    var body: some View {
        Image(systemName: symbol)
            .font(.system(size: 12, weight: .semibold))
            .foregroundStyle(.white)
            .frame(width: Self.size, height: Self.size)
            .background(color.gradient, in: .rect(cornerRadius: 6, style: .continuous))
            .accessibilityHidden(true)
    }
}
