import InbieMail
import SwiftUI

/// The Spaces in the sidebar: each top-level Space, then the Spaces inside it, indented one step. A
/// Space that holds Spaces shows or hides them with the chevron after its count; the rows stay flush
/// with the rest of the sidebar, with no disclosure triangle in front.
struct SpaceRows: View {
    let model: MailModel
    @AppStorage("collapsedSpaces") private var collapsed = CollapsedSpaces()

    var body: some View {
        ForEach(Space.nested(model.spaces), id: \.space.id) { outer, inner in
            row(outer, isExpanded: inner.isEmpty ? nil : isExpanded(outer.id))
            if !collapsed.contains(outer.id) {
                ForEach(inner) { space in
                    row(space, isIndented: true)
                }
            }
        }
    }

    private func row(_ space: Space, isIndented: Bool = false, isExpanded: Binding<Bool>? = nil) -> some View {
        SidebarRow(
            title: space.name,
            symbol: space.symbol,
            tint: space.color.tint,
            count: model.unreadCounts.count(in: .space(space.id)),
            isIndented: isIndented,
            isExpanded: isExpanded
        )
        .tag(MailScope.space(space.id))
        .spaceRowMenu(space, model: model)
    }

    private func isExpanded(_ id: Space.ID) -> Binding<Bool> {
        Binding {
            !collapsed.contains(id)
        } set: { isExpanded in
            collapsed.setCollapsed(!isExpanded, id)
        }
    }
}
