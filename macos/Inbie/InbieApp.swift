import SwiftUI

@main
struct InbieApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate

    var body: some Scene {
        Window("Inbie", id: "main") {
            MainView(model: delegate.model)
        }
        .defaultSize(width: 760, height: 480)
        .commands {
            SidebarCommands()
            ToolbarCommands()
        }
    }
}
