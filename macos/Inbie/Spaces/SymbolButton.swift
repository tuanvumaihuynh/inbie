import SwiftUI

struct SymbolButton: View {
    let symbol: SpaceSymbol
    let tint: Color
    @Binding var selection: String

    private static let side: CGFloat = 30

    var body: some View {
        Button(action: select) {
            Label(symbol.title, systemImage: symbol.rawValue)
                .labelStyle(.iconOnly)
                .font(.title3)
                .foregroundStyle(isSelected ? AnyShapeStyle(tint) : AnyShapeStyle(.secondary))
                .frame(width: Self.side, height: Self.side)
                .background(
                    isSelected ? AnyShapeStyle(tint.opacity(0.15)) : AnyShapeStyle(.quaternary.opacity(0.5)),
                    in: shape
                )
                .overlay {
                    if isSelected {
                        shape.strokeBorder(tint, lineWidth: 1.5)
                    }
                }
                .contentShape(shape)
        }
        .buttonStyle(.plain)
        .help(symbol.title)
        .accessibilityAddTraits(isSelected ? .isSelected : [])
    }

    private var shape: RoundedRectangle {
        RoundedRectangle(cornerRadius: 8)
    }

    private var isSelected: Bool {
        selection == symbol.rawValue
    }

    private func select() {
        selection = symbol.rawValue
    }
}
