import Foundation
import Testing

@testable import InbieKit

private let coreBinary = URL(filePath: #filePath)
    .appending(path: "../../../../../bin/inbie")
    .standardizedFileURL

private let coreBinaryExists = FileManager.default.isExecutableFile(atPath: coreBinary.path(percentEncoded: false))
private let missingBinary: Comment = "bin/inbie is missing: run `task build` at the repository root first"

@MainActor
@Suite(.timeLimit(.minutes(1)))
struct CoreClientTests {
    @Test(.enabled(if: coreBinaryExists, missingBinary))
    func readsAndWritesTheConfigOfARunningCore() async throws {
        let directory = try ShortDirectory()
        defer { directory.remove() }
        let first = core(in: directory)
        let restarted = core(in: directory)

        try await stopping([first, restarted]) {
            try first.start()
            let client = CoreClient(socketPath: directory.path("inbie.sock"))
            var events = client.events().makeAsyncIterator()

            let loaded = try #require(await nextConfig(&events))
            #expect(loaded.config.spaces.isEmpty)

            let config = try await client.config()
            #expect(config.path == directory.path("config.toml"))
            #expect(config.config.spaces.isEmpty)

            let space = Inbie_V1_Space.with {
                $0.id = "work"
                $0.color = "blue"
                $0.symbol = "briefcase"
                $0.aliases = ["hello@app1.com"]
            }
            try await client.putSpace(space)

            let changed = try #require(await nextConfig(&events))
            #expect(changed.config.spaces == [space])

            await first.stop()
            #expect(!first.isRunning)
            var event = await events.next(isolation: #isolation)
            while let current = event, !isDisconnection(current) {
                event = await events.next(isolation: #isolation)
            }
            guard event != nil else {
                Issue.record("expected a disconnected event")
                return
            }

            try restarted.start()
            let reloaded = try #require(await nextConfig(&events))
            #expect(reloaded.config.spaces == [space])
        }
    }

    @Test(.enabled(if: coreBinaryExists, missingBinary))
    func secondCoreOnTheSocketFails() async throws {
        let directory = try ShortDirectory()
        defer { directory.remove() }
        let first = core(in: directory)
        let second = core(in: directory)
        let client = CoreClient(socketPath: directory.path("inbie.sock"))

        try await stopping([first, second]) {
            #expect(try await first.startUnlessAnswered(by: client) == .answering)
            #expect(try await second.startUnlessAnswered(by: client) == .alreadyRunning)
            #expect(!second.isRunning)

            try second.start()

            #expect(try await eventually { !second.isRunning })
            await second.stop()
            #expect(first.isRunning)
            _ = try await client.version()
        }
    }

    /// Runs `body`, then stops the cores, also when `body` throws.
    private func stopping(_ cores: [CoreProcess], after body: () async throws -> Void) async throws {
        let result: Result<Void, any Error>
        do {
            try await body()
            result = .success(())
        } catch {
            result = .failure(error)
        }
        for core in cores {
            await core.stop()
        }
        try result.get()
    }

    private func core(in directory: ShortDirectory) -> CoreProcess {
        CoreProcess(
            executable: coreBinary,
            arguments: [
                "server", "run",
                "--socket", directory.path("inbie.sock"),
                "--config", directory.path("config.toml"),
                "--data-dir", directory.path("data"),
            ],
            output: .nullDevice
        )
    }

    private func isDisconnection(_ event: CoreEvent) -> Bool {
        if case .disconnected = event {
            return true
        }
        return false
    }

    private func nextConfig(_ events: inout AsyncStream<CoreEvent>.Iterator) async -> Inbie_V1_ConfigLoaded? {
        while let event = await events.next(isolation: #isolation) {
            if case .configLoaded(let loaded) = event {
                return loaded
            }
        }
        return nil
    }
}
