import SwiftUI

/// The first row of a pane or page: its tile, title and what it is for, with its action on the right.
struct SpaceSettingsHeader<Action: View>: View {
    let title: String
    let description: String
    let symbol: String
    let color: Color
    @ViewBuilder var action: Action

    var body: some View {
        HStack(spacing: 10) {
            SettingsTile(symbol: symbol, color: color, size: 30)
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: title)
                    .font(.headline)
                    .accessibilityAddTraits(.isHeader)
                Text(description)
                    .font(.callout)
                    .foregroundStyle(.secondary)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            action
        }
        .padding(.vertical, 2)
    }
}

extension SpaceSettingsHeader where Action == EmptyView {
    init(title: String, description: String, symbol: String, color: Color) {
        self.init(title: title, description: description, symbol: symbol, color: color) {
            EmptyView()
        }
    }
}
