import InbieMail
import SwiftUI

extension View {
    /// Asks before `delete` removes the Space, as Settings and the sidebar both do.
    func spaceDeletionDialog(
        _ space: Space?,
        isPresented: Binding<Bool>,
        delete: @escaping (Space) -> Void
    ) -> some View {
        confirmationDialog(
            "Delete “\(space?.name ?? "")”?",
            isPresented: isPresented,
            titleVisibility: .visible,
            presenting: space
        ) { space in
            Button("Delete Space", role: .destructive) {
                delete(space)
            }
            Button("Cancel", role: .cancel) {}
        } message: { _ in
            Text("Mail in this Space stays in All Inboxes. Nothing is deleted from your accounts.")
        }
    }
}
