import SwiftUI

/// Sets a message you sent apart with a rule on its leading edge.
struct SentRule: ViewModifier {
    let isShown: Bool
    let color: Color

    private static let width: CGFloat = 2
    private static let inset: CGFloat = 16

    func body(content: Content) -> some View {
        content
            .padding(.leading, isShown ? Self.inset : 0)
            .overlay(alignment: .leading) {
                if isShown {
                    color
                        .frame(width: Self.width)
                        .accessibilityHidden(true)
                }
            }
    }
}
