import InbieMail
import SwiftUI

struct MailCommands: Commands {
    let model: MailModel
    let content: MenuContent

    private static let numberedSpaces = 9

    var body: some Commands {
        @Bindable var model = model
        let target = content.target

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
            Button("Flagged") {
                model.sidebarSelection = .flagged
            }
            Divider()
            Toggle("Show Unread Only", isOn: $model.unreadOnly)
        }

        CommandMenu("Message") {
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
            Divider()
            Menu("Move to Space") {
                if let target {
                    SpaceMenuItems(model: model, spaces: content.spaces, target: target)
                }
            }
            .disabled(target == nil)
            Menu("Labels") {
                if let target {
                    LabelMenuItems(model: model, labels: content.labels, target: target)
                }
            }
            .disabled(target == nil)
            Divider()
            Button("Copy for Agent", action: model.copyForAgent)
                .keyboardShortcut("c", modifiers: [.shift, .command])
                .disabled(target == nil)
        }
    }

    private func shortcut(forSpaceAt index: Int) -> KeyboardShortcut? {
        guard index < Self.numberedSpaces else {
            return nil
        }
        return KeyboardShortcut(KeyEquivalent(Character("\(index + 1)")))
    }
}
