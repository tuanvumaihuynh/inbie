import SwiftUI

@main
struct InbieApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    @ObservedObject private var menu = MenuState.shared

    var body: some Scene {
        Window("Inbie", id: "main") {
            MainView(model: delegate.mail)
                .addAccountSheet(accounts: delegate.accounts, mail: delegate.mail)
        }
        .defaultSize(width: 1280, height: 800)
        .commands {
            SidebarCommands()
            ToolbarCommands()
            MailCommands(model: delegate.mail, content: menu.content)
            AccountCommands(accounts: delegate.accounts)
        }

        Settings {
            SettingsView(core: delegate.model, accounts: delegate.accounts, navigation: delegate.settings)
        }
        .defaultSize(width: 715, height: 560)
        .windowResizability(.contentMinSize)
    }
}
