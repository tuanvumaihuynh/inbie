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
            if target?.isInSpam == true {
                Button("Not Spam", systemImage: "tray.and.arrow.down", action: toggleSpam)
                    .labelStyle(.titleAndIcon)
                    .help("Not Spam (⇧⌘J)")
                    .disabled(target?.canChangeSpam != true)
            } else {
                Button("Report Spam", systemImage: "xmark.bin", action: toggleSpam)
                    .help("Report Spam (⇧⌘J)")
                    .disabled(target?.canChangeSpam != true)
            }
            Button("Move to…", systemImage: "folder") {
                model.isShowingMovePopover.toggle()
            }
            .help("Move to… (⇧⌘M)")
            .disabled(target?.canMove != true)
            .popover(isPresented: Bindable(model).isShowingMovePopover, arrowEdge: .bottom) {
                if let target {
                    MovePopover(
                        account: model.account(id: target.accountID),
                        targets: model.moveTargets(forAccount: target.accountID),
                        currentID: target.currentMailboxID
                    ) { mailbox in
                        model.move(target, to: mailbox)
                    }
                }
            }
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

    private func toggleSpam() {
        if let target {
            model.toggleSpam(target)
        }
    }

    private func toggleFlag() {
        if let target {
            model.toggleFlag(target)
        }
    }
}
