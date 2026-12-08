import InbieMail
import SwiftUI

extension View {
    /// Asks before `delete` removes the Space, as Settings and the sidebar both do. A Space that holds
    /// Spaces asks whether they go too or move to the top level; `delete` hears `true` when they go.
    func spaceDeletionDialog(
        _ space: Space?,
        among spaces: [Space],
        isPresented: Binding<Bool>,
        delete: @escaping (Space, Bool) -> Void
    ) -> some View {
        confirmationDialog(
            "Delete “\(space?.name ?? "")”?",
            isPresented: isPresented,
            titleVisibility: .visible,
            presenting: space
        ) { space in
            if Space.inner(of: space.id, among: spaces).isEmpty {
                Button("Delete Space", role: .destructive) {
                    delete(space, false)
                }
            } else {
                Button("Keep Them at the Top Level") {
                    delete(space, false)
                }
                Button("Delete Them Too", role: .destructive) {
                    delete(space, true)
                }
            }
            Button("Cancel", role: .cancel) {}
        } message: { space in
            Text(verbatim: message(for: space, among: spaces))
        }
    }
}

private func message(for space: Space, among spaces: [Space]) -> String {
    let inner = Space.inner(of: space.id, among: spaces)
    let kept = "Nothing is deleted from your accounts."
    guard !inner.isEmpty else {
        return "Mail in this Space stays in All Inboxes. \(kept)"
    }
    let names = inner.map(\.name).formatted(.list(type: .and))
    return "“\(space.name)” holds \(names). Keep them at the top level, or delete them too? "
        + "Mail in these Spaces stays in All Inboxes. \(kept)"
}
