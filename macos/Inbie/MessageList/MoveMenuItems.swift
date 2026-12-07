import InbieMail
import SwiftUI

/// The thread's own account's mailboxes, as Apple Mail's Move To menu lists them.
struct MoveMenuItems: View {
    let model: MailModel
    let target: ThreadTarget

    var body: some View {
        ForEach(model.moveTargets(forAccount: target.accountID)) { item in
            Button(item.depth == 0 ? item.title : item.path) {
                model.move(target, to: item.mailbox)
            }
            .disabled(item.id == target.currentMailboxID)
        }
    }
}
