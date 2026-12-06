import InbieKit
import SwiftUI

/// The current page, under its title and the Back and Forward buttons.
struct SettingsDetail: View {
    let core: CoreModel
    let accounts: AccountsModel
    let navigation: SettingsNavigation

    var body: some View {
        ZStack {
            switch navigation.history.current {
            case .pane(.core):
                CoreSettings(model: core)
            case .pane(.reading):
                ReadingSettings()
            case .pane(.accounts), .account:
                AccountSettings(model: accounts, navigation: navigation)
            }
        }
        .navigationTitle(title)
        .toolbar {
            ToolbarItem(placement: .navigation) {
                ControlGroup {
                    Button("Back", systemImage: "chevron.left", action: navigation.goBack)
                        .disabled(!navigation.history.canGoBack)
                        .help("Back")
                    Button("Forward", systemImage: "chevron.right", action: navigation.goForward)
                        .disabled(!navigation.history.canGoForward)
                        .help("Forward")
                }
                .controlGroupStyle(.navigation)
            }
        }
    }

    private var title: String {
        if case .account(let id) = navigation.history.current, let account = accounts.account(id: id) {
            account.email
        } else {
            navigation.history.current.pane.title
        }
    }
}
