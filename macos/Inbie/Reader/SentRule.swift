import SwiftUI

/// Sets a message you sent apart with a rule in the margin before it. The rule hangs
/// outside the message, so the message stays in line with the subject above it and
/// with messages you did not send.
struct SentRule: ViewModifier {
    let isShown: Bool
    let color: Color

    private static let width: CGFloat = 2
    /// From the rule's leading edge to the message's.
    private static let gap: CGFloat = 14

    func body(content: Content) -> some View {
        content
            .overlay(alignment: .leading) {
                if isShown {
                    color
                        .frame(width: Self.width)
                        .offset(x: -Self.gap)
                        .accessibilityHidden(true)
                }
            }
    }
}
