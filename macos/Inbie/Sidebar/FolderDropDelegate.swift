import InbieMail
import SwiftUI

/// Takes a thread dragged from the list when the folder belongs to the thread's account; other
/// accounts' folders refuse it.
struct FolderDropDelegate: DropDelegate {
    let model: MailModel
    let mailbox: Mailbox
    @Binding var isTargeted: Bool

    func validateDrop(info: DropInfo) -> Bool {
        info.hasItemsConforming(to: [.plainText]) && model.canDrop(on: mailbox)
    }

    func dropEntered(info: DropInfo) {
        isTargeted = true
    }

    func dropExited(info: DropInfo) {
        isTargeted = false
    }

    func dropUpdated(info: DropInfo) -> DropProposal? {
        DropProposal(operation: model.canDrop(on: mailbox) ? .move : .forbidden)
    }

    func performDrop(info: DropInfo) -> Bool {
        isTargeted = false
        guard model.canDrop(on: mailbox), let provider = info.itemProviders(for: [.plainText]).first else {
            return false
        }
        let model = model
        let mailbox = mailbox
        // The text names the thread, so a drag from another app never moves the last one dragged here.
        _ = provider.loadTransferable(type: String.self) { result in
            guard case .success(let text) = result else {
                return
            }
            Task { @MainActor in
                model.dropThread(named: text, on: mailbox)
            }
        }
        return true
    }
}
