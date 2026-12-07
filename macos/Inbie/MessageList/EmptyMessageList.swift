import InbieMail
import SwiftUI

struct EmptyMessageList: View {
    let searchText: String
    var scope: MailScope = .allInboxes

    var body: some View {
        if !searchText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            ContentUnavailableView.search(text: searchText)
        } else if scope == .mailbox(.junk) {
            ContentUnavailableView(
                "No Messages",
                systemImage: "tray",
                description: Text("Mail your accounts mark as spam shows up here.")
            )
        } else {
            ContentUnavailableView("No Messages", systemImage: "tray")
        }
    }
}
