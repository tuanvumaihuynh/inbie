import AppKit

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    let model = CoreModel()
    private var isQuitting = false

    func applicationDidFinishLaunching(_ notification: Notification) {
        model.start()
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        true
    }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        if !isQuitting {
            isQuitting = true
            Task {
                await model.stop()
                sender.reply(toApplicationShouldTerminate: true)
            }
        }

        return .terminateLater
    }
}
