import InbieMail
import SwiftUI

struct MailCommands: Commands {
    let model: MailModel
    let content: MenuContent
    @Environment(\.openWindow) private var openWindow

    private static let numberedSpaces = 9

    var body: some Commands {
        @Bindable var model = model
        let target = content.target
        let cannotReply = target?.canReply != true || content.isShowingSheet

        CommandGroup(replacing: .newItem) {
            Button("New Message", action: newMessage)
                .keyboardShortcut("n")
                .disabled(content.isShowingSheet)
        }

        CommandMenu("Mailbox") {
            Button("All Inboxes") {
                model.sidebarSelection = .allInboxes
            }
            .keyboardShortcut("0")
            ForEach(content.spaces.enumerated(), id: \.element.id) { index, space in
                Button(space.name) {
                    model.sidebarSelection = .space(space.id)
                }
                .keyboardShortcut(shortcut(forSpaceAt: index))
            }
            ForEach(MailScope.mailboxRows, id: \.self) { scope in
                Button(scope.title(among: content.spaces)) {
                    model.sidebarSelection = scope
                }
            }
            Divider()
            Button("New Space…", action: newSpace)
                .disabled(content.isShowingSheet)
            Divider()
            Toggle("Show Unread Only", isOn: $model.unreadOnly)
        }

        CommandMenu("Message") {
            Button("Reply") {
                model.openReply(.reply)
            }
            .keyboardShortcut("r")
            .disabled(cannotReply)
            Button("Reply All") {
                model.openReply(.replyAll)
            }
            .keyboardShortcut("r", modifiers: [.shift, .command])
            .disabled(cannotReply)
            Button("Forward") {
                model.openReply(.forward)
            }
            .keyboardShortcut("f", modifiers: [.shift, .command])
            .disabled(cannotReply)
            Divider()
            Button("Archive") {
                if let target = model.selectedTarget {
                    model.archive(target)
                }
            }
            .keyboardShortcut("a", modifiers: [.control, .command])
            .disabled(target?.canArchive != true)
            Button("Move to Trash") {
                if let target = model.selectedTarget {
                    model.moveToTrash(target)
                }
            }
            .disabled(target?.canDelete != true)
            Button(target?.spamTitle ?? "Report Spam") {
                if let target = model.selectedTarget {
                    model.toggleSpam(target)
                }
            }
            .keyboardShortcut("j", modifiers: [.shift, .command])
            .disabled(target?.canChangeSpam != true)
            Button("Move to…") {
                // The popover hangs on the main window's toolbar.
                openWindow(id: "main")
                model.showMovePopover()
            }
            .keyboardShortcut("m", modifiers: [.shift, .command])
            .disabled(target?.canMove != true || content.isShowingSheet)
            Divider()
            Button(target?.seenTitle ?? "Mark as Read") {
                if let target = model.selectedTarget {
                    model.toggleSeen(target)
                }
            }
            .keyboardShortcut("u", modifiers: [.shift, .command])
            .disabled(target == nil)
            Button(target?.flagTitle ?? "Flag") {
                if let target = model.selectedTarget {
                    model.toggleFlag(target)
                }
            }
            .keyboardShortcut("l", modifiers: [.shift, .command])
            .disabled(target == nil)
            if !content.capabilities.isDisjoint(with: [.spaceMoves, .labels]) {
                Divider()
            }
            if content.capabilities.contains(.spaceMoves) {
                Menu("Move to Space") {
                    if let target {
                        SpaceMenuItems(model: model, spaces: content.spaces, target: target)
                    }
                }
                .disabled(target == nil)
            }
            if content.capabilities.contains(.labels) {
                Menu("Labels") {
                    if let target {
                        LabelMenuItems(model: model, labels: content.labels, target: target)
                    }
                }
                .disabled(target == nil)
            }
        }
    }

    private func newMessage() {
        // The sheet belongs to the main window, which may be closed or behind Settings.
        openWindow(id: "main")
        model.openCompose()
    }

    private func newSpace() {
        openWindow(id: "main")
        model.openNewSpace()
    }

    private func shortcut(forSpaceAt index: Int) -> KeyboardShortcut? {
        guard index < Self.numberedSpaces else {
            return nil
        }
        return KeyboardShortcut(KeyEquivalent(Character("\(index + 1)")))
    }
}
