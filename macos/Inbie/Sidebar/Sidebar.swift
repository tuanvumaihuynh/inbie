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
