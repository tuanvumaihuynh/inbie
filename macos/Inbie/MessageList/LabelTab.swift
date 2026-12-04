import SwiftUI

struct LabelTab: View {
    let title: String
    let symbol: String
    let isSelected: Bool
    let action: () -> Void

    var body: some View {
        if isSelected {
            Button(title, systemImage: symbol, action: action)
                .labelStyle(.titleAndIcon)
                .buttonStyle(.borderedProminent)
                .accessibilityAddTraits(.isSelected)
        } else {
            Button(title, systemImage: symbol, action: action)
                .labelStyle(.iconOnly)
                .buttonStyle(.bordered)
                .help(title)
        }
    }
}
