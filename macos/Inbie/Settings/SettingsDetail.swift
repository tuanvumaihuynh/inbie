import InbieKit
import SwiftUI

/// The current page, under its title and the Back and Forward buttons.
struct SettingsDetail: View {
    let core: CoreModel
    let accounts: AccountsModel
    let mail: MailModel
    let navigation: SettingsNavigation

    var body: some View {
        ZStack {
            switch navigation.history.current {
            case .pane(.core):
                CoreSettings(model: core)
            case .pane(.notifications):
                NotificationSettings(mail: mail)
            case .pane(.reading):
                ReadingSettings(mail: mail)
            case .pane(.accounts), .account:
                AccountSettings(model: accounts, navigation: navigation)
            case .pane(.spaces), .space:
                SpaceSettings(mail: mail, navigation: navigation)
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
        } else if case .space(let id) = navigation.history.current,
            let space = mail.spaces.first(where: { $0.id == id })
        {
            space.name
        } else {
            navigation.history.current.pane.title
        }
    }
}
