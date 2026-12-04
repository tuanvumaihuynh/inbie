import InbieMailMock
import SwiftUI

@main
struct InbieApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    @State private var mail = MailModel(store: MockMailStore())

    var body: some Scene {
        Window("Inbie", id: "main") {
            MainView(model: mail)
        }
        .defaultSize(width: 1280, height: 800)
        .commands {
            SidebarCommands()
            ToolbarCommands()
        }

        Settings {
            SettingsView(core: delegate.model)
        }
    }
}
