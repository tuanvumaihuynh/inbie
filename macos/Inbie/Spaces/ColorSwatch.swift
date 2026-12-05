import InbieMail
import SwiftUI

struct ColorSwatch: View {
    let color: SpaceColor
    @Binding var selection: SpaceColor

    private static let diameter: CGFloat = 22

    var body: some View {
        Button(action: select) {
            Circle()
                .fill(color.tint)
                .frame(width: Self.diameter, height: Self.diameter)
                .overlay {
                    if isSelected {
                        Circle()
                            .strokeBorder(color.tint, lineWidth: 2)
                            .padding(-4)
                    }
                }
                .contentShape(.circle)
        }
        .buttonStyle(.plain)
        .help(color.name)
        .accessibilityLabel(color.name)
        .accessibilityAddTraits(isSelected ? .isSelected : [])
    }

    private var isSelected: Bool {
        selection == color
    }

    private func select() {
        selection = color
    }
}
