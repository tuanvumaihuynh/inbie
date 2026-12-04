import SwiftUI

struct EmptyMessageList: View {
    let searchText: String

    var body: some View {
        if searchText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            ContentUnavailableView("No Messages", systemImage: "tray")
        } else {
            ContentUnavailableView.search(text: searchText)
        }
    }
}
