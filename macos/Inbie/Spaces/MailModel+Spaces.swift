import InbieMail
import os

extension MailModel {
    func openNewSpace() {
        guard !isShowingSheet else {
            return
        }
        newSpaceDraft = NewSpaceDraft()
    }

    func createSpace() {
        guard let draft = newSpaceDraft, !draft.isCreating, let newSpace = draft.outgoing else {
            return
        }
        draft.isCreating = true
        enqueue { [self] in
            do {
                let space = try await store.createSpace(newSpace)
                // The sidebar needs the row before it can select it.
                await reload()
                if newSpaceDraft === draft {
                    newSpaceDraft = nil
                }
                sidebarSelection = .space(space.id)
                showToast("Created \(space.name)")
            } catch {
                Self.logger.error("create a Space: \(error.localizedDescription, privacy: .public)")
                draft.problem = error.localizedDescription
                announce(draft.problem)
            }
            draft.isCreating = false
        }
    }

    /// The Space that lists the address as a route of its own. An address a `*@domain` route only covers
    /// is still free: an exact route wins over the pattern.
    func space(listing address: String) -> Space? {
        spaces.first { space in
            space.routes.contains { $0.pattern.caseInsensitiveCompare(address) == .orderedSame }
        }
    }
}
