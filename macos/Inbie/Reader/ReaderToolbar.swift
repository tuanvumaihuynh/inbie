import InbieMail
import SwiftUI

struct ReaderToolbar: ToolbarContent {
    let model: MailModel
    let spaces: [Space]
    let target: ThreadTarget?

    var body: some ToolbarContent {
        ToolbarSpacer(.flexible)
        ToolbarItemGroup {
            Button("Reply", systemImage: "arrowshape.turn.up.left", action: reply)
                .help("Reply (⌘R)")
                .disabled(target?.canReply != true)
            Button("Reply All", systemImage: "arrowshape.turn.up.left.2", action: replyAll)
                .help("Reply All (⇧⌘R)")
                .disabled(target?.canReply != true)
            Button("Forward", systemImage: "arrowshape.turn.up.right", action: forward)
                .help("Forward (⇧⌘F)")
                .disabled(target?.canReply != true)
        }
        ToolbarSpacer(.fixed)
        ToolbarItemGroup {
            Button("Archive", systemImage: "archivebox", action: archive)
                .help("Archive (⌃⌘A)")
                .disabled(target?.canArchive != true)
            Button("Delete", systemImage: "trash", action: moveToTrash)
                .help("Move to Trash (⌫)")
                .disabled(target?.canDelete != true)
        }
        ToolbarSpacer(.fixed)
        ToolbarItemGroup {
            if model.capabilities.contains(.spaceMoves) {
                Menu("Move to Space", systemImage: "folder") {
                    if let target {
                        SpaceMenuItems(model: model, spaces: spaces, target: target)
                    }
                }
                .help("Move to Space")
                .disabled(target == nil)
            }
            Button(action: toggleFlag) {
                Label {
                    Text(target?.flagTitle ?? "Flag")
                } icon: {
                    if target?.isFlagged == true {
                        Image(systemName: "flag.fill")
                            .foregroundStyle(.orange)
                    } else {
                        Image(systemName: "flag")
                    }
                }
            }
            .help("Flag (⇧⌘L)")
            .disabled(target == nil)
            Button("Copy for Agent", systemImage: "doc.on.doc", action: model.copyForAgent)
                .help("Copy for Agent (⇧⌘C)")
                .disabled(target == nil)
        }
    }

    private func reply() {
        model.openReply(.reply)
    }

    private func replyAll() {
        model.openReply(.replyAll)
    }

    private func forward() {
        model.openReply(.forward)
    }

    private func archive() {
        if let target {
            model.archive(target)
        }
    }

    private func moveToTrash() {
        if let target {
            model.moveToTrash(target)
        }
    }

    private func toggleFlag() {
        if let target {
            model.toggleFlag(target)
        }
    }
}
