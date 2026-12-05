import InbieMail
import SwiftUI

/// The column left of a row, which holds its one mark.
struct ThreadGutter: View {
    let mark: ThreadMark?
    @Environment(\.backgroundProminence) private var backgroundProminence

    static let width: CGFloat = 8

    var body: some View {
        let isSelected = backgroundProminence == .increased
        ZStack {
            switch mark {
            case .unread:
                Circle()
                    .fill(isSelected ? AnyShapeStyle(.primary) : AnyShapeStyle(.tint))
                    .accessibilityLabel("Unread")
            case .replied:
                Image(systemName: "arrowshape.turn.up.left")
                    .font(.system(size: 9, weight: .semibold))
                    .foregroundStyle(isSelected ? AnyShapeStyle(.primary) : AnyShapeStyle(.secondary))
                    // A little wider than the column, and centred on it as the dot is.
                    .fixedSize()
                    .accessibilityLabel("Replied")
            case nil:
                Color.clear
                    .accessibilityHidden(true)
            }
        }
        .frame(width: Self.width, height: Self.width)
        .padding(.top, 4)
    }
}
