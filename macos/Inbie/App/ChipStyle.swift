import InbieMail
import SwiftUI

struct ChipStyle: ViewModifier {
    var color: LabelColor?
    @Environment(\.backgroundProminence) private var backgroundProminence

    func body(content: Content) -> some View {
        content
            .font(.subheadline.weight(.medium))
            .lineLimit(1)
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .foregroundStyle(foreground)
            .background(background, in: .rect(cornerRadius: 5))
    }

    private var foreground: AnyShapeStyle {
        if backgroundProminence == .increased {
            AnyShapeStyle(.primary)
        } else if let color {
            AnyShapeStyle(color.tint.mix(with: .primary, by: 0.3))
        } else {
            AnyShapeStyle(.secondary)
        }
    }

    private var background: AnyShapeStyle {
        if backgroundProminence == .increased {
            AnyShapeStyle(.quaternary)
        } else if let color {
            AnyShapeStyle(color.tint.opacity(0.15))
        } else {
            AnyShapeStyle(.fill.tertiary)
        }
    }
}
