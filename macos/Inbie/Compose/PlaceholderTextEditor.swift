import SwiftUI

struct PlaceholderTextEditor: View {
    let placeholder: String
    @Binding var text: String

    /// How far the system text view insets its text.
    private static let textInset: CGFloat = 5

    var body: some View {
        TextEditor(text: $text)
            .font(.body)
            .scrollContentBackground(.hidden)
            .accessibilityLabel(placeholder)
            .overlay(alignment: .topLeading) {
                if text.isEmpty {
                    Text(placeholder)
                        .foregroundStyle(.tertiary)
                        .padding(.leading, Self.textInset)
                        .allowsHitTesting(false)
                        .accessibilityHidden(true)
                }
            }
    }
}
