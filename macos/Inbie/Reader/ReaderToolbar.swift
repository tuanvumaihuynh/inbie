import InbieMail
import SwiftUI

struct ReaderToolbar: ToolbarContent {
    let model: MailModel
    let spaces: [Space]
    let target: ThreadTarget?

    var body: some ToolbarContent {
        ToolbarSpacer(.flexible)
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
            Menu("Move to Space", systemImage: "folder") {
                if let target {
                    SpaceMenuItems(model: model, spaces: spaces, target: target)
                }
            }
            .help("Move to Space")
            .disabled(target == nil)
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
