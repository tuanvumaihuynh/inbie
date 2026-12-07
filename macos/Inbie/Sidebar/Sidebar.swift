import InbieMail
import SwiftUI

struct Sidebar: View {
    @Bindable var model: MailModel

    var body: some View {
        List(selection: $model.sidebarSelection) {
            SidebarRow(
                title: MailScope.allInboxes.title(among: model.spaces),
                symbol: MailScope.allInboxes.symbolName,
                count: model.unreadCounts.allInboxes
            )
            .tag(MailScope.allInboxes)

            Section {
                ForEach(model.spaces) { space in
                    SidebarRow(
                        title: space.name,
                        symbol: space.symbol,
                        tint: space.color.tint,
                        count: model.unreadCounts.count(in: .space(space.id))
                    )
                    .tag(MailScope.space(space.id))
                    .spaceRowMenu(space, model: model)
                }
            } header: {
                SpacesHeader(model: model)
            }
            // The outline can't expand a section with no rows, so it would keep the first Space hidden
            // until relaunch. A new identity when the section fills or empties builds it afresh.
            .id(model.spaces.isEmpty)

            Section("Mailboxes") {
                ForEach(MailScope.mailboxRows, id: \.self) { scope in
                    SidebarRow(
                        title: scope.title(among: model.spaces),
                        symbol: scope.symbolName,
                        tint: scope == .flagged ? .orange : nil,
                        count: model.unreadCounts.count(in: scope)
                    )
                    .tag(scope)
                }
            }
        }
    }
}
