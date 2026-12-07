import SwiftUI

/// A header line of the compose window: a dimmed title ending in a colon, then the field.
struct FieldRow<Content: View>: View {
    let title: String
    @ViewBuilder let content: Content

    static var titleWidth: CGFloat { 56 }

    var body: some View {
        HStack(spacing: 8) {
            Text(title)
                .foregroundStyle(.secondary)
                .frame(width: Self.titleWidth, alignment: .trailing)
                .accessibilityHidden(true)
            content
                .frame(maxWidth: .infinity, alignment: .leading)
        }
        .frame(minHeight: 32)
        .padding(.horizontal, 14)
        .overlay(alignment: .bottom) {
            Divider()
        }
    }
}
