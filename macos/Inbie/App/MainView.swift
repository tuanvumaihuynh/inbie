import SwiftUI

struct MainView: View {
    @Bindable var model: MailModel
    @FocusState private var isSidebarFocused: Bool

    var body: some View {
        NavigationSplitView {
            Sidebar(model: model)
                .focused($isSidebarFocused)
                .navigationSplitViewColumnWidth(min: 180, ideal: 220, max: 320)
        } content: {
            MessageList(model: model)
                .navigationSplitViewColumnWidth(min: 300, ideal: 364, max: 480)
        } detail: {
            Reader(model: model)
                .navigationSplitViewColumnWidth(min: 400, ideal: 696)
        }
        .searchable(text: $model.searchText, placement: .toolbar, prompt: "Search")
        .defaultFocus($isSidebarFocused, true)
        .frame(minWidth: 900, minHeight: 520)
        .task {
            await model.followChanges()
        }
        .task(id: model.query) {
            await model.reload()
        }
    }
}
