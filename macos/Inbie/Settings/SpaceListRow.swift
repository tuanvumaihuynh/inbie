import InbieMail
import SwiftUI

struct SpaceListRow: View {
    let space: Space
    /// How many Spaces are inside this one.
    var innerCount = 0
    /// Whether the row is a Space inside another, indented under it.
    var isInner = false

    var body: some View {
        HStack(spacing: 10) {
            SettingsTile(symbol: space.symbol, color: space.color.tint)
                // The tile sits under the title of the Space it is inside.
                .padding(.leading, isInner ? SettingsTile.defaultSize + 10 : 0)
            VStack(alignment: .leading, spacing: 2) {
                HStack(alignment: .firstTextBaseline, spacing: 6) {
                    Text(verbatim: space.name)
                    Text(verbatim: summary)
                        .font(.callout)
                        .foregroundStyle(.secondary)
                }
                if !space.routes.isEmpty {
                    // Verbatim: a localized string would turn an address into a link.
                    Text(verbatim: space.routes.map(\.pattern).joined(separator: ", "))
                        .font(.callout)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .truncationMode(.tail)
                }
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

    /// The routes, and the Spaces inside, each left out when there are none.
    private var summary: String {
        var parts: [String] = []
        if !space.routes.isEmpty {
            parts.append(space.routes.count == 1 ? "1 address" : "\(space.routes.count) routes")
        }
        if innerCount > 0 {
            parts.append(innerCount == 1 ? "1 Space inside" : "\(innerCount) Spaces inside")
        }
        return parts.isEmpty ? "No addresses" : parts.joined(separator: " · ")
    }
}
