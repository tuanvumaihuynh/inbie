import Foundation
import Testing

@testable import InbieKit

@Suite(.timeLimit(.minutes(1)))
struct CoreProcessTests {
    @MainActor
    @Test func stopKillsAProcessThatIgnoresTheRequestToEnd() async throws {
        let directory = try ShortDirectory()
        defer { directory.remove() }
        let ready = directory.path("ready")
        let stalled = CoreProcess(
            executable: URL(filePath: "/bin/sh"),
            // An ignored signal stays ignored across exec.
            arguments: ["-c", #"trap "" TERM; : > "$0"; exec sleep 30"#, ready]
        )
        try stalled.start()
        #expect(await eventually { FileManager.default.fileExists(atPath: ready) })

        let started = ContinuousClock.now
        stalled.stop(timeout: 0.3)
        let waited = ContinuousClock.now - started

        #expect(!stalled.isRunning)
        #expect(waited >= .milliseconds(300))
        #expect(waited < .seconds(3))
    }

    @Test func otherExitsAreNotGivingWay() async throws {
        let failing = CoreProcess(executable: URL(filePath: "/bin/sh"), arguments: ["-c", "exit 1"])
        try failing.start()

        #expect(await eventually { !failing.isRunning })
        #expect(!failing.gaveWayToAnotherCore)
    }
}
