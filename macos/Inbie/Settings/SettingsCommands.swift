import SwiftUI

/// Settings… in the app menu, which opens the Settings window.
///
/// Settings is a `Window` scene, not a `Settings` scene: the window a `Settings` scene makes has no
/// full-size content view, so its sidebar does not float and the toolbar's Back button lands on it.
struct SettingsCommands: Commands {
    @Environment(\.openWindow) private var openWindow

    var body: some Commands {
        CommandGroup(replacing: .appSettings) {
            Button("Settings…") {
                openWindow(id: SettingsView.windowID)
            }
            .keyboardShortcut(",")
        }
    }
}
