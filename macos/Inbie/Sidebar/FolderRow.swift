import InbieMail
import SwiftUI

/// A folder or a Gmail label, which lists its mail and takes threads of its account dropped on it.
struct FolderRow: View {
    let model: MailModel
    let mailbox: Mailbox
    let provider: MailProvider
    @State private var isTargeted = false

    var body: some View {
        SidebarRow(
            title: mailbox.name,
            symbol: provider == .gmail ? "tag" : "folder",
            count: mailbox.unreadCount
        )
        .fontWeight(isTargeted ? .semibold : nil)
        .tag(MailScope.mailboxID(mailbox.id))
        .onDrop(of: [.plainText], delegate: FolderDropDelegate(model: model, mailbox: mailbox, isTargeted: $isTargeted))
    }
}
