import Foundation
import Testing

@testable import InbieKit

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct CoreProcessTests {
    @Test func stopKillsAProcessThatIgnoresTheRequestToEndWithoutBlocking() async throws {
        let directory = try ShortDirectory()
        defer { directory.remove() }
        let ready = directory.path("ready")
        let stalled = CoreProcess(
            executable: URL(filePath: "/bin/sh"),
            // An ignored signal stays ignored across exec.
            arguments: ["-c", #"trap "" TERM; : > "$0"; exec sleep 30"#, ready]
        )
        try stalled.start()
        #expect(try await eventually { FileManager.default.fileExists(atPath: ready) })
        var ticks = 0
        let ticker = Task {
            while !Task.isCancelled {
                ticks += 1
                try? await Task.sleep(for: .milliseconds(10))
            }
        }

        let started = ContinuousClock.now
        await stalled.stop(timeout: .milliseconds(300))
        let waited = ContinuousClock.now - started
        ticker.cancel()

        #expect(!stalled.isRunning)
        #expect(waited >= .milliseconds(300))
        #expect(waited < .seconds(3))
        // The main actor ran other work while the stop waited.
        #expect(ticks > 5)
    }

    @Test func stopStillEndsTheProcessWhenItsTaskIsCancelled() async throws {
        let sleeping = CoreProcess(executable: URL(filePath: "/bin/sleep"), arguments: ["30"])
        try sleeping.start()

        let stopping = Task { await sleeping.stop() }
        stopping.cancel()
        await stopping.value

        #expect(!sleeping.isRunning)
    }

    @Test func nothingIsStartedAfterADeadlineSpentOnTheFirstProbe() async throws {
        let directory = try ShortDirectory()
        defer { directory.remove() }
        let socketPath = directory.path("stalled.sock")
        // A core that takes the request and never finishes its answer.
        let stalled = try await StubServer(
            socketPath: socketPath,
            response: .init(contentType: "application/proto", chunks: [], ends: false)
        )
        let process = CoreProcess(executable: URL(filePath: "/usr/bin/true"))
        var starts = 0

        do {
            let began = ContinuousClock.now
            let startup = try await process.startUnlessAnswered(
                by: CoreClient(socketPath: socketPath),
                timeout: .milliseconds(300),
                onStart: { _ in starts += 1 }
            )

            #expect(startup == .notAnswering)
            #expect(starts == 0)
            #expect(ContinuousClock.now - began < .seconds(2))
        } catch {
            try? await stalled.stop()
            throw error
        }
        try await stalled.stop()
    }

    @Test func aFailingProcessIsNotStartedAgain() async throws {
        let directory = try ShortDirectory()
        defer { directory.remove() }
        let failing = CoreProcess(executable: URL(filePath: "/bin/sh"), arguments: ["-c", "exit 1"])
        var starts = 0

        let startup = try await failing.startUnlessAnswered(
            by: CoreClient(socketPath: directory.path("inbie.sock")),
            onStart: { _ in starts += 1 }
        )

        #expect(startup == .notAnswering)
        #expect(starts == 1)
    }
}
