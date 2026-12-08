import InbieMail
import SwiftUI
import os

extension MailModel {
    func openNewSpace() {
        openNewSpace(inside: nil)
    }

    /// Opens the New Space sheet with the Space it goes inside already chosen.
    func openNewSpace(inside parentID: Space.ID?) {
        guard !isShowingSheet else {
            return
        }
        newSpaceDraft = NewSpaceDraft(parentID: parentID)
    }

    /// Creates the Space, then hands it to `created`. A refusal stays on the draft, in the store's words.
    func createSpace(from draft: NewSpaceDraft, then created: @escaping @MainActor (Space) -> Void) {
        guard draft.canCreate else {
            return
        }
        let newSpace = draft.outgoing
        draft.isCreating = true
        enqueue { [self] in
            do {
                let space = try await store.createSpace(newSpace)
                // The sidebar needs the row before it can select it.
                await reload()
                created(space)
            } catch {
                Self.logger.error("create a Space: \(error.localizedDescription, privacy: .public)")
                draft.problem = error.localizedDescription
                AccessibilityNotification.Announcement(error.localizedDescription).post()
            }
            draft.isCreating = false
        }
    }

    /// What the main window does with a Space created from its sheet.
    func show(created space: Space) {
        sidebarSelection = .space(space.id)
        showToast("Created \(space.name)")
    }

    /// Saves the Space, and returns why the store refused it, in its words.
    func updateSpace(_ space: Space) async -> String? {
        do {
            _ = try await store.updateSpace(space)
        } catch {
            Self.logger.error("update a Space: \(error.localizedDescription, privacy: .public)")
            await reload()
            return error.localizedDescription
        }
        await reload()
        return nil
    }

    /// Deletes the Space, and the Spaces inside it with `deletingInner`; otherwise they move to the top
    /// level. Returns the IDs of the Spaces that are gone, empty when the store refused.
    func deleteSpace(_ space: Space, deletingInner: Bool) async -> Set<Space.ID> {
        let inner = Space.inner(of: space.id, among: spaces).map(\.id)
        do {
            try await store.deleteSpace(id: space.id, deletingInner: deletingInner)
        } catch {
            Self.logger.error("delete a Space: \(error.localizedDescription, privacy: .public)")
            showToast(error.localizedDescription)
            return []
        }
        let deleted = Set(deletingInner ? inner + [space.id] : [space.id])
        if case .space(let id) = scope, deleted.contains(id) {
            sidebarSelection = .allInboxes
        }
        await reload()
        showToast("Deleted Space “\(space.name)” — mail stays in All Inboxes")
        return deleted
    }

    /// The addresses mail came to, the one with the most mail first. None when the store can't say.
    func receivedAddresses() async -> [ReceivedAddress] {
        do {
            return try await store.receivedAddresses()
        } catch {
            Self.logger.error("list received addresses: \(error.localizedDescription, privacy: .public)")
            return []
        }
    }
}
