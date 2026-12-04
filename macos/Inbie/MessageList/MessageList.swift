import InbieMail
import SwiftUI

struct MessageList: View {
    @Bindable var model: MailModel

    var body: some View {
        let dates = MailDateText()
        List(model.rows, selection: $model.selectedThreadID) { summary in
            ThreadRow(
                content: ThreadRowContent(
                    summary,
                    in: model.scope,
                    spaces: model.spaces,
                    labels: model.labels,
                    dates: dates
                )
            )
        }
        .listStyle(.inset)
        .id(model.listedView)
        .overlay {
            if model.hasLoaded && model.rows.isEmpty {
                EmptyMessageList(searchText: model.searchText)
            }
        }
        .safeAreaBar(edge: .top) {
            LabelTabs(model: model)
        }
        .navigationTitle(model.scope.title(among: model.spaces))
        .navigationSubtitle(ListSubtitle.text(for: model.rows))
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
        }
    }
}
