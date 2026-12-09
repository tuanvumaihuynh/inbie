import InbieMail
import SwiftUI

extension View {
    /// Edit Space…, New Space Inside… and Delete Space… on a Space's row in the sidebar.
    func spaceRowMenu(_ space: Space, model: MailModel) -> some View {
        modifier(SpaceRowMenu(space: space, model: model))
    }
}

private struct SpaceRowMenu: ViewModifier {
    let space: Space
    let model: MailModel
    @Environment(SettingsNavigation.self) private var settings
    @Environment(\.openWindow) private var openWindow
    @State private var isConfirmingDeletion = false

    func body(content: Content) -> some View {
        content
            .contextMenu {
                Button("Edit Space…", action: edit)
                // Spaces nest one level deep, so only a top-level Space takes Spaces.
                if space.parentID == nil {
                    Button("New Space Inside…") {
                        model.openNewSpace(inside: space.id)
                    }
                }
                Divider()
                Button("Delete Space…") {
                    isConfirmingDeletion = true
                }
            }
            .spaceDeletionDialog(space, among: model.spaces, isPresented: $isConfirmingDeletion) {
                space, deletingInner in
                Task {
                    _ = await model.deleteSpace(space, deletingInner: deletingInner)
                }
            }
    }

    private func edit() {
        settings.openSpace(space.id)
        openWindow(id: SettingsView.windowID)
    }
}
