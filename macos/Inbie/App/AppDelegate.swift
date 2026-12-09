import AppKit
import InbieKit
import InbieMail
import InbieMailMock

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    let model = CoreModel()
    let settings = SettingsNavigation()
    private(set) lazy var mail = MailModel(store: makeMailStore())
    // The mail window lists the accounts' addresses and mail, so it reads them again.
    private(set) lazy var accounts = AccountsModel(store: mail.store) { [weak self] in
        Task {
            await self?.mail.reload()
        }
    }
    private(set) lazy var notifier = MailNotifier(mail: mail)
    private var isQuitting = false

    func applicationDidFinishLaunching(_ notification: Notification) {
        model.start()
        accounts.start()
        notifier.start()
        MessageWebViewPool.shared.warmUp()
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

    private func makeMailStore() -> any MailStore {
        #if DEBUG
            // `-InbieMockStore YES` shows made-up mail, to try the app without real mail.
            if UserDefaults.standard.bool(forKey: "InbieMockStore") {
                return MockMailStore(sendDelay: .seconds(10), signInDelay: .seconds(1))
            }
        #endif
        return ConnectMailStore(client: model.client)
    }
}
