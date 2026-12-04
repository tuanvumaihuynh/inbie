import AppKit

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    let model = CoreModel()

    func applicationDidFinishLaunching(_ notification: Notification) {
        Task {
            await model.run()
        }
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        true
    }

    func applicationWillTerminate(_ notification: Notification) {
        model.stop()
    }
}
