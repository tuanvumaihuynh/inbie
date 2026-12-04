import SwiftUI

/// A header line of a message being written: a dimmed title, then the field.
struct FieldRow<Content: View>: View {
    let title: String
    let titleWidth: CGFloat
    var spacing: CGFloat = 8
    @ViewBuilder let content: Content

    var body: some View {
        HStack(spacing: spacing) {
            Text(title)
                .foregroundStyle(.secondary)
                .frame(width: titleWidth, alignment: .leading)
            content
        }
    }
}
