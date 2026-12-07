import InbieMail
import SwiftUI

/// An account's folders and Gmail labels, nested. Its header collapses it and then shows the unread
/// total of what it hides.
struct AccountSection: View {
    let model: MailModel
    let section: AccountFolders
    @AppStorage("collapsedAccounts") private var collapsed = CollapsedAccounts()

    var body: some View {
        Section(isExpanded: isExpanded) {
            OutlineGroup(section.folders, children: \.children) { node in
                FolderRow(model: model, mailbox: node.mailbox, provider: section.account.provider)
            }
        } header: {
            AccountHeader(account: section.account, count: collapsed.headerCount(of: section))
        }
        // A new account has no folders until its first sync, and the outline can't expand an empty
        // section, so the folders would stay hidden. A new identity when it fills rebuilds the section.
        .id(section.folders.isEmpty)
    }

    private var isExpanded: Binding<Bool> {
        Binding {
            !collapsed.contains(section.id)
        } set: { isExpanded in
            collapsed.setCollapsed(!isExpanded, section.id)
        }
    }
}
