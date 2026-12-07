import SwiftUI

struct MainView: View {
    @Bindable var model: MailModel
    @FocusState private var isSidebarFocused: Bool
    @Environment(\.undoManager) private var undoManager

    var body: some View {
        NavigationSplitView {
            Sidebar(model: model)
                .focused($isSidebarFocused)
                .navigationSplitViewColumnWidth(min: 170, ideal: 220, max: 300)
        } content: {
            MessageList(model: model)
                .navigationSplitViewColumnWidth(min: 230, ideal: 320, max: 460)
        } detail: {
            Reader(model: model)
                .navigationSplitViewColumnWidth(min: 380, ideal: 696)
        }
        .searchable(text: $model.searchText, placement: .toolbar, prompt: "Search")
        .onSubmit(of: .search, model.searchServers)
        .defaultFocus($isSidebarFocused, true)
        .frame(minWidth: 780, minHeight: 520)
        .overlay(alignment: .bottom) {
            ToastView(model: model)
        }
        .sheet(item: $model.composeDraft) { draft in
            ComposeSheet(model: model, draft: draft)
        }
        .sheet(item: $model.newSpaceDraft) { draft in
            NewSpaceSheet(model: model, draft: draft)
        }
        .onChange(of: undoManager, initial: true) {
            model.undoManager = undoManager
        }
        .onChange(of: model.menuContent, initial: true) {
            MenuState.shared.update(model.menuContent)
        }
        .task {
            await model.followChanges()
        }
        .task {
            await model.followOutbox()
        }
        .task(id: model.query) {
            await model.reload()
        }
    }
}
