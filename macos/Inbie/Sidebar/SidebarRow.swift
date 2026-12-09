import SwiftUI

struct SidebarRow: View {
    let title: String
    let symbol: String
    var tint: Color?
    let count: Int
    /// Indents the row one step, so its icon sits under the title of the row it belongs to.
    var isIndented = false
    /// Shows a chevron after the count that shows or hides the rows under this one. The rest of the
    /// row still selects it.
    var isExpanded: Binding<Bool>?

    var body: some View {
        Label {
            if let isExpanded {
                HStack(spacing: 6) {
                    Text(title)
                    Spacer(minLength: 0)
                    if count > 0 {
                        Text(count, format: .number)
                            .monospacedDigit()
                            .foregroundStyle(.secondary)
                    }
                    DisclosureChevron(isExpanded: isExpanded)
                }
            } else {
                Text(title)
            }
        } icon: {
            SidebarIcon(symbol: symbol, tint: tint)
        }
        // The chevron row draws its count itself, before the chevron.
        .badge(isExpanded == nil ? count : 0)
        .padding(.leading, isIndented ? Self.indent : 0)
    }

    /// About a sidebar icon and the gap after it, which puts an indented icon under the title above.
    private static let indent: CGFloat = 24
}

/// The trailing chevron of a sidebar row that holds rows: down while they show, right while hidden.
private struct DisclosureChevron: View {
    @Binding var isExpanded: Bool

    var body: some View {
        Button {
            withAnimation {
                isExpanded.toggle()
            }
        } label: {
            Image(systemName: isExpanded ? "chevron.down" : "chevron.right")
                .font(.caption.weight(.semibold))
                .foregroundStyle(.secondary)
                // Both chevrons take the same width, so the count does not move when one turns.
                .frame(width: 12, height: 16)
                .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(isExpanded ? "Hide Spaces Inside" : "Show Spaces Inside")
    }
}

/// The sidebar ignores `listItemTint` on macOS 26, so the row colors its icon itself,
/// and turns it white on the selected row's accent background, as system rows do.
private struct SidebarIcon: View {
    let symbol: String
    let tint: Color?

    @Environment(\.backgroundProminence) private var prominence

    var body: some View {
        Image(systemName: symbol)
            .foregroundStyle(style)
    }

    private var style: AnyShapeStyle {
        if prominence == .increased {
            AnyShapeStyle(.white)
        } else if let tint {
            AnyShapeStyle(tint)
        } else {
            AnyShapeStyle(.tint)
        }
    }
}
