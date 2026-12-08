import InbieMail
import SwiftUI

extension View {
    /// Edit Space… and Delete Space… on a Space's row in the sidebar.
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
                Button("Delete Space…") {
                    isConfirmingDeletion = true
                }
            }
            .spaceDeletionDialog(space, isPresented: $isConfirmingDeletion) { space in
                Task {
                    _ = await model.deleteSpace(space)
                }
            }
    }

    private func edit() {
        settings.openSpace(space.id)
        openWindow(id: SettingsView.windowID)
    }
}
