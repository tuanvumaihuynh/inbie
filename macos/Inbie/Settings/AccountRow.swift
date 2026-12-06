import SwiftUI

struct AccountRow: View {
    let address: String
    let status: String

    var body: some View {
        HStack(spacing: 10) {
            SettingsTile(symbol: "envelope.fill", color: .blue)
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: address)
                    .lineLimit(1)
                    .truncationMode(.middle)
                Text(verbatim: status)
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .lineLimit(2)
                    .help(status)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            Image(systemName: "chevron.right")
                .font(.callout.weight(.semibold))
                .foregroundStyle(.tertiary)
                .accessibilityHidden(true)
        }
        .padding(.vertical, 2)
        .contentShape(.rect)
        .accessibilityElement(children: .combine)
    }
}
