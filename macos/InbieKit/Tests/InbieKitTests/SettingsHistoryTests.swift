import Testing

@testable import InbieKit

struct SettingsHistoryTests {
    @Test
    func startsWithNowhereToGo() {
        let history = SettingsHistory(.reading)

        #expect(history.current == .pane(.reading))
        #expect(!history.canGoBack)
        #expect(!history.canGoForward)
    }

    @Test
    func goesBackAndForwardOverVisitedPages() {
        var history = SettingsHistory(.accounts)
        history.visit(.account(id: "1"))
        history.visit(.pane(.reading))

        history.goBack()
        #expect(history.current == .account(id: "1"))
        history.goBack()
        #expect(history.current == .pane(.accounts))
        #expect(!history.canGoBack)
        history.goForward()
        history.goForward()
        #expect(history.current == .pane(.reading))
        #expect(!history.canGoForward)
    }

    @Test
    func visitingTheCurrentPageRecordsNothing() {
        var history = SettingsHistory(.accounts)
        history.visit(.pane(.accounts))

        #expect(!history.canGoBack)
    }

    @Test
    func visitingAfterGoingBackDropsTheWayForward() {
        var history = SettingsHistory(.accounts)
        history.visit(.pane(.reading))
        history.goBack()

        history.visit(.pane(.core))

        #expect(!history.canGoForward)
        history.goBack()
        #expect(history.current == .pane(.accounts))
    }

    @Test
    func removingTheShownAccountReturnsToTheList() {
        var history = SettingsHistory(.accounts)
        history.visit(.account(id: "1"))

        history.forgetAccounts { $0 == "1" }

        #expect(history.current == .pane(.accounts))
        #expect(!history.canGoBack)
        #expect(!history.canGoForward)
    }

    @Test
    func removingAnAccountLeavesNoStepThatChangesNothing() {
        var history = SettingsHistory(.reading)
        history.visit(.pane(.accounts))
        history.visit(.account(id: "1"))
        history.visit(.pane(.accounts))
        history.visit(.account(id: "2"))
        history.visit(.account(id: "1"))
        history.visit(.pane(.core))
        history.goBack()
        history.goBack()

        history.forgetAccounts { $0 == "1" }

        #expect(history.current == .account(id: "2"))
        history.goForward()
        #expect(history.current == .pane(.core))
        #expect(!history.canGoForward)
        history.goBack()
        history.goBack()
        #expect(history.current == .pane(.accounts))
        history.goBack()
        #expect(history.current == .pane(.reading))
        #expect(!history.canGoBack)
    }

    @Test
    func deletingTheShownSpaceReturnsToTheList() {
        var history = SettingsHistory(.spaces)
        history.visit(.space(id: "acme"))
        history.visit(.account(id: "acme"))
        history.goBack()

        history.forgetSpaces { $0 == "acme" }

        #expect(history.current == .pane(.spaces))
        #expect(!history.canGoBack)
        history.goForward()
        #expect(history.current == .account(id: "acme"))
    }
}
