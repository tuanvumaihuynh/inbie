import SwiftUI

struct ThreadContextMenu: View {
    let model: MailModel
    let target: ThreadTarget

    var body: some View {
        Button(target.seenTitle, systemImage: target.hasUnread ? "envelope.open" : "envelope.badge") {
            model.toggleSeen(target)
        }
        Button(target.flagTitle, systemImage: target.isFlagged ? "flag.slash" : "flag") {
            model.toggleFlag(target)
        }
        if target.canArchive || target.canDelete || target.canChangeSpam || target.canMove {
            Divider()
        }
        if target.canArchive {
            Button("Archive", systemImage: "archivebox") {
                model.archive(target)
            }
        }
        if target.canDelete {
            Button("Move to Trash", systemImage: "trash", role: .destructive) {
                model.moveToTrash(target)
            }
        }
        if target.canChangeSpam {
            Button(target.spamTitle, systemImage: target.spamSymbol) {
                model.toggleSpam(target)
            }
        }
        if target.canMove {
            Menu("Move To", systemImage: "folder") {
                MoveMenuItems(model: model, target: target)
            }
        }
        if !model.capabilities.isDisjoint(with: [.spaceMoves, .labels]) {
            Divider()
        }
        if model.capabilities.contains(.spaceMoves) {
            Menu("Move to Space", systemImage: "folder") {
                SpaceMenuItems(model: model, spaces: model.spaces, target: target)
            }
        }
        if model.capabilities.contains(.labels) {
            Menu("Labels", systemImage: "tag") {
                LabelMenuItems(model: model, labels: model.labels, target: target)
            }
        }
    }
}
