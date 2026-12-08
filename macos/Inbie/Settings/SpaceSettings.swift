import InbieKit
import InbieMail
import SwiftUI

/// The Spaces pane: the list of Spaces, or the page of one of them.
struct SpaceSettings: View {
    let mail: MailModel
    let navigation: SettingsNavigation
    @State private var newSpace: NewSpaceDraft?
    @State private var deletionCandidate: Space?
    @State private var isConfirmingDeletion = false

    var body: some View {
        // Not a Group, which would restart the sheet's state on every move between the list and a page.
        ZStack {
            if case .space(let id) = navigation.history.current, let space = mail.spaces.first(where: { $0.id == id }) {
                SpacePage(mail: mail, space: space, delete: askToDelete)
            } else {
                SpaceList(spaces: mail.spaces, navigation: navigation) {
                    newSpace = NewSpaceDraft()
                }
            }
        }
        .sheet(item: $newSpace) { draft in
            NewSpaceSheet(model: mail, draft: draft) { space in
                navigation.openSpace(space.id)
            }
        }
        .spaceDeletionDialog(deletionCandidate, among: mail.spaces, isPresented: $isConfirmingDeletion) {
            space, deletingInner in
            Task {
                let deleted = await mail.deleteSpace(space, deletingInner: deletingInner)
                if !deleted.isEmpty {
                    navigation.forgetSpaces { deleted.contains($0) }
                }
            }
        }
    }

    private func askToDelete(_ space: Space) {
        deletionCandidate = space
        isConfirmingDeletion = true
    }
}
