import InbieKit
import Observation

/// Where the Settings window is. It lives as long as the app, so closing the window loses nothing.
@MainActor
@Observable
final class SettingsNavigation {
    private(set) var history = SettingsHistory(.accounts)
    var search = ""
    @ObservationIgnored private var isRestored = false

    var selectedPane: SettingsPane? {
        get {
            history.current.pane
        }
        set {
            // The list writes its selection back, which must not leave an account's page.
            if let newValue, newValue != history.current.pane {
                history.visit(.pane(newValue))
            }
        }
    }

    /// Starts on the pane used last, the first time the window shows.
    func restore(_ pane: SettingsPane) {
        if !isRestored {
            isRestored = true
            history = SettingsHistory(pane)
        }
    }

    func openAccount(_ id: String) {
        history.visit(.account(id: id))
    }

    func openSpace(_ id: String) {
        // Opening Settings on the page must not go back to the pane used last.
        isRestored = true
        history.visit(.space(id: id))
    }

    func goBack() {
        history.goBack()
    }

    func goForward() {
        history.goForward()
    }

    func forgetAccounts(where isGone: (String) -> Bool) {
        history.forgetAccounts(where: isGone)
    }

    func forgetSpaces(where isGone: (String) -> Bool) {
        history.forgetSpaces(where: isGone)
    }
}
