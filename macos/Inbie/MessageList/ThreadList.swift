import InbieMail
import SwiftUI

struct ThreadList: View {
    @Bindable var model: MailModel
    @FocusState private var isFocused: Bool
    /// The height of a row as it lays itself out. Every row has the same height.
    @State private var rowHeight: CGFloat = 0
    /// What an inset list adds above and below a row's content.
    private static let rowInsets: CGFloat = 8

    var body: some View {
        let dates = MailDateText()
        ScrollViewReader { scroll in
            List(selection: $model.selectedThreadID) {
                ForEach(model.rows) { summary in
                    ThreadRow(
                        model: model,
                        threadID: summary.id,
                        content: ThreadRowContent(
                            summary,
                            in: model.scope,
                            spaces: model.spaces,
                            labels: model.labels,
                            dates: dates
                        )
                    )
                    .contentShape(.rect)
                    .onGeometryChange(for: CGFloat.self) { proxy in
                        proxy.size.height
                    } action: { height in
                        rowHeight = max(rowHeight, height)
                    }
                    .onDrag {
                        model.dragProvider(for: summary)
                    }
                    // The selection does not change on a click on the selected row, which still opens it.
                    .simultaneousGesture(
                        TapGesture().onEnded {
                            reopen(summary.id)
                        }
                    )
                }
                if model.hasMoreRows {
                    LoadingRow(model: model)
                }
            }
            .listStyle(.inset)
            // The list sizes a row it inserts above others, such as new mail, too short for it,
            // and does not measure it again, so the subject and preview were cut off. Rows are
            // never shorter than one laid out on its own.
            .environment(\.defaultMinListRowHeight, rowHeight > 0 ? rowHeight + Self.rowInsets : 0)
            .contextMenu(forSelectionType: MailThread.ID.self) { ids in
                if let target = ids.first.flatMap(model.target(for:)) {
                    ThreadContextMenu(model: model, target: target)
                }
            } primaryAction: { ids in
                if let id = ids.first {
                    model.open(id)
                    model.editDraft(inThread: id)
                }
            }
            .onKeyPress(keys: ["e", "j", "k", "r"], phases: [.down, .repeat]) { press in
                handle(press, scrollingWith: scroll)
            }
            .onDeleteCommand(perform: deleteCommand)
            .focused($isFocused)
            .onChange(of: model.listFocusRequests) {
                // After the closed composer has let go of the keyboard.
                Task {
                    isFocused = true
                }
            }
        }
    }

    private func reopen(_ id: MailThread.ID) {
        if model.selectedThreadID == id {
            model.open(id)
        }
    }

    private func handle(_ press: KeyPress, scrollingWith scroll: ScrollViewProxy) -> KeyPress.Result {
        guard press.modifiers.isDisjoint(with: [.command, .control, .option, .shift]) else {
            return .ignored
        }
        if press.key == "e" {
            // A held key must not archive one thread after another.
            if press.phase == .down, let target = model.selectedTarget {
                model.archive(target)
            }
        } else if press.key == "r" {
            if press.phase == .down {
                model.openReply(.reply)
            }
        } else if let id = model.openRow(offsetBy: press.key == "j" ? 1 : -1) {
            scroll.scrollTo(id)
        }
        return .handled
    }

    /// Nil disables Edit > Delete.
    private var deleteCommand: (() -> Void)? {
        guard let target = model.selectedTarget, target.canDelete else {
            return nil
        }
        return { model.moveToTrash(target) }
    }
}
