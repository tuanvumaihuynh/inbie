import InbieMail
import SwiftUI

struct MessageList: View {
    @Bindable var model: MailModel

    var body: some View {
        ThreadList(model: model)
            .id(model.listedView)
            .overlay {
                if model.hasLoaded && model.rows.isEmpty {
                    EmptyMessageList(searchText: model.searchText, scope: model.scope)
                }
            }
            .safeAreaBar(edge: .top) {
                if model.capabilities.contains(.labels) {
                    LabelTabs(model: model)
                }
            }
            .safeAreaBar(edge: .bottom) {
                if !model.outboxProblems.isEmpty {
                    OutboxBar(model: model, messages: model.outboxProblems)
                }
            }
            .navigationTitle(model.listTitle)
            .navigationSubtitle(
                ListSubtitle.text(for: model.rows, hasMore: model.hasMoreRows, account: model.listAccount?.email)
            )
            .toolbar {
                if let space = model.spaces.first(where: { model.scope == .space($0.id) }) {
                    ToolbarItem(placement: .navigation) {
                        Image(systemName: space.symbol)
                            .foregroundStyle(space.color.tint)
                            .accessibilityHidden(true)
                    }
                    .sharedBackgroundVisibility(.hidden)
                }
                ToolbarItem(placement: .primaryAction) {
                    Toggle("Unread", systemImage: "line.3.horizontal.decrease.circle", isOn: $model.unreadOnly)
                        .help("Filter Unread")
                }
                ToolbarItem(placement: .primaryAction) {
                    Button("New Message", systemImage: "square.and.pencil", action: model.openCompose)
                        .help("New Message (⌘N)")
                }
            }
    }
}
