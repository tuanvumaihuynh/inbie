import InbieCompose
import SwiftUI

@main
struct InbieApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    @ObservedObject private var menu = MenuState.shared

    var body: some Scene {
        Window("Inbie", id: "main") {
            MainView(model: delegate.mail)
                // A Space's row in the sidebar opens its page in Settings.
                .environment(delegate.settings)
                .addAccountSheet(accounts: delegate.accounts, mail: delegate.mail)
        }
        .defaultSize(width: 1280, height: 800)
        .commands {
            SidebarCommands()
            ToolbarCommands()
            MailCommands(model: delegate.mail, content: menu.content)
            AccountCommands(accounts: delegate.accounts)
        }

        WindowGroup("New Message", id: ComposeWindow.sceneID, for: ComposeSession.ID.self) { $sessionID in
            ComposeWindow(model: delegate.mail, sessionID: sessionID)
        }
        .defaultSize(width: 640, height: 600)
        .restorationBehavior(.disabled)

        Settings {
            SettingsView(
                core: delegate.model,
                accounts: delegate.accounts,
                mail: delegate.mail,
                navigation: delegate.settings
            )
        }
        .defaultSize(width: 715, height: 560)
        .windowResizability(.contentMinSize)
    }
}
