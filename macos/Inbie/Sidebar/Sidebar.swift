import InbieMail
import InbieMailMock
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

            // The outline can't expand a section that had no rows, so a first Space added to an
            // empty section stayed hidden until relaunch. Each state gets its own section.
            if model.spaces.isEmpty {
                Section {
                } header: {
                    SpacesHeader(model: model)
                }
            } else {
                Section {
                    SpaceRows(model: model)
                } header: {
                    SpacesHeader(model: model)
                }
            }

            Section("Mailboxes") {
                ForEach(MailScope.mailboxRows, id: \.self) { scope in
                    SidebarRow(
                        title: scope.title(among: model.spaces),
                        symbol: scope.symbolName,
                        tint: scope == .flagged ? .orange : nil,
                        count: model.sidebarCount(of: scope)
                    )
                    .tag(scope)
                }
            }

            ForEach(model.accountFolders) { section in
                AccountSection(model: model, section: section)
            }
        }
    }
}

#Preview("Sidebar, Gmail and IMAP accounts") {
    let model = MailModel(store: MockMailStore())
    NavigationSplitView {
        Sidebar(model: model)
            .navigationSplitViewColumnWidth(220)
    } detail: {
        Text(verbatim: "")
    }
    .frame(width: 520, height: 760)
    .task {
        await model.reload()
    }
}

#Preview("Sidebar, a Space inside another") {
    let store = MockMailStore()
    let model = MailModel(store: store)
    NavigationSplitView {
        Sidebar(model: model)
            .navigationSplitViewColumnWidth(220)
    } detail: {
        Text(verbatim: "")
    }
    .frame(width: 520, height: 760)
    .task {
        if var lumen = await store.spaces().first(where: { $0.id == "lumen" }) {
            lumen.parentID = "work"
            _ = try? await store.updateSpace(lumen)
        }
        await model.reload()
    }
}
