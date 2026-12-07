import SwiftUI

/// Add Account… in the app menu, below Settings, as Apple Mail has it.
struct AccountCommands: Commands {
    let accounts: AccountsModel
    @Environment(\.openWindow) private var openWindow

    var body: some Commands {
        CommandGroup(after: .appSettings) {
            Button("Add Account…") {
                openWindow(id: "main")
                accounts.startAddingInWindow()
            }
        }
    }
}
