import SwiftUI

/// A white symbol on a colored rounded square, which marks a pane or an account.
struct SettingsTile: View {
    let symbol: String
    let color: Color
    var size: CGFloat = Self.defaultSize

    static let defaultSize: CGFloat = 22

    var body: some View {
        // Fitted to a box, not set by font size: a list's labels scale their icons, and a wide symbol
        // such as "at" would otherwise reach the tile's edges. System Settings keeps about this margin.
        Image(systemName: symbol)
            .resizable()
            .scaledToFit()
            .fontWeight(.semibold)
            .foregroundStyle(.white)
            .frame(width: size * 0.6, height: size * 0.6)
            .frame(width: size, height: size)
            .background(color.gradient, in: .rect(cornerRadius: size * 0.27, style: .continuous))
            .accessibilityHidden(true)
    }
}
