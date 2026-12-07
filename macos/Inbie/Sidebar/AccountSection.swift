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
    }

    private var isExpanded: Binding<Bool> {
        Binding {
            !collapsed.contains(section.id)
        } set: { isExpanded in
            collapsed.setCollapsed(!isExpanded, section.id)
        }
    }
}
