import SwiftUI

struct SidebarRow: View {
    let title: String
    let symbol: String
    var tint: Color?
    let count: Int

    var body: some View {
        Label {
            Text(title)
        } icon: {
            SidebarIcon(symbol: symbol, tint: tint)
        }
        .badge(count)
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
