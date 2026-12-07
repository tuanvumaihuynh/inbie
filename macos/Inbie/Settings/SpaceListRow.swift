import InbieMail
import SwiftUI

struct SpaceListRow: View {
    let space: Space

    var body: some View {
        HStack(spacing: 10) {
            SettingsTile(symbol: space.symbol, color: space.color.tint)
            VStack(alignment: .leading, spacing: 2) {
                HStack(alignment: .firstTextBaseline, spacing: 6) {
                    Text(verbatim: space.name)
                    Text(routeCount)
                        .font(.callout)
                        .foregroundStyle(.secondary)
                }
                // Verbatim: a localized string would turn an address into a link.
                Text(verbatim: space.routes.map(\.pattern).joined(separator: ", "))
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                    .truncationMode(.tail)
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

    private var routeCount: String {
        space.routes.count == 1 ? "1 address" : "\(space.routes.count) routes"
    }
}
