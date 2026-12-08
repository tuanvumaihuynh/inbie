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
            SettingsCommands()
            AccountCommands(accounts: delegate.accounts)
        }

        WindowGroup("New Message", id: ComposeWindow.sceneID, for: ComposeSession.ID.self) { $sessionID in
            ComposeWindow(model: delegate.mail, sessionID: sessionID)
        }
        .defaultSize(width: 640, height: 600)
        .restorationBehavior(.disabled)

        Window("Settings", id: SettingsView.windowID) {
            SettingsView(
                core: delegate.model,
                accounts: delegate.accounts,
                mail: delegate.mail,
                navigation: delegate.settings
            )
        }
        .defaultSize(width: 715, height: 560)
        .windowResizability(.contentMinSize)
        .windowToolbarStyle(.unified)
        .restorationBehavior(.disabled)
        // Settings… in the app menu opens it, not the Window menu.
        .commandsRemoved()
    }
}
