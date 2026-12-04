import InbieMail
import SwiftUI

struct LabelChip: View {
    let model: MailModel
    let threadID: MailThread.ID
    /// Nil when the thread no longer carries what the chip showed.
    let title: String?
    let color: LabelColor?

    @State private var editor: LabelEditor?
    @State private var openedTitle = ""

    var body: some View {
        // The chip stays, unseen, while its popover is open: removing it would close the popover.
        if title != nil || editor != nil {
            Button(action: openEditor) {
                Text(title ?? openedTitle)
                    .modifier(ChipStyle(color: color))
            }
            .buttonStyle(.plain)
            .help("Labels")
            .opacity(title == nil ? 0 : 1)
            .popover(item: $editor, arrowEdge: .bottom) { editor in
                LabelPopover(editor: editor)
            }
        }
    }

    private func openEditor() {
        openedTitle = title ?? ""
        Task {
            let sender = await model.latestSender(of: threadID)
            editor = LabelEditor(model: model, threadID: threadID, sender: sender)
        }
    }
}
