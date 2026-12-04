import SwiftUI

struct SidebarRow: View {
    let title: String
    let symbol: String
    var tint: Color?
    let count: Int

    var body: some View {
        Label(title, systemImage: symbol)
            .listItemTint(tint.map { .fixed($0) })
            .badge(count)
    }
}
