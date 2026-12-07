import SwiftUI

/// The top of a pane: its icon, title and one line on what it holds, with the pane's main action.
struct SettingsPaneHeader<Icon: View, Action: View>: View {
    let title: String
    let description: LocalizedStringKey
    @ViewBuilder let icon: Icon
    @ViewBuilder let action: Action

    var body: some View {
        HStack(spacing: 10) {
            icon
            VStack(alignment: .leading, spacing: 1) {
                Text(verbatim: title)
                    .font(.headline)
                    .lineLimit(1)
                    .truncationMode(.middle)
                Text(description)
                    .font(.callout)
                    .foregroundStyle(.secondary)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            action
        }
        .accessibilityElement(children: .contain)
    }
}
