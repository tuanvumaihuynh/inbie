import Testing

@testable import InbieKit

struct AccountStatusTests {
    private let account = Inbie_V1_Account.with { $0.imapHost = "imap.example.org" }

    @Test(arguments: [
        (Inbie_V1_SyncProgress.Phase.connecting, "", "Connecting…"),
        (.headers, "", "Downloading headers: 120 of 680"),
        (.bodies, "", "Downloading messages: 120 of 680"),
        (.idle, "", "Up to date"),
        (.paused, "the password was refused", "Paused: the password was refused"),
        (.paused, "", "Paused"),
        (.unspecified, "", "imap.example.org"),
    ])
    func saysHowFarTheSyncIs(phase: Inbie_V1_SyncProgress.Phase, error: String, expected: String) {
        let progress = Inbie_V1_SyncProgress.with {
            $0.phase = phase
            $0.done = 120
            $0.total = 680
            $0.error = error
        }

        #expect(account.statusText(progress) == expected)
    }

    @Test
    func namesTheServerBeforeAnyProgress() {
        #expect(account.statusText(nil) == "imap.example.org")
    }
}
