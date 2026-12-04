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
            while case .configLoaded = event {
                event = await events.next(isolation: #isolation)
            }
            guard case .disconnected = event else {
                Issue.record("expected a disconnected event")
                return
            }

            try restarted.start()
            let reloaded = try #require(await nextConfig(&events))
            #expect(reloaded.config.spaces == [space])
        }
    }

    @Test(.enabled(if: coreBinaryExists, missingBinary))
    func secondCoreOnTheSocketGivesWay() async throws {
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
            #expect(second.gaveWayToAnotherCore)
            await second.stop()
            #expect(first.isRunning)
            _ = try await client.version()
        }
    }

    @Test(.enabled(if: coreBinaryExists, missingBinary))
    func startsAgainWhenTheCoreItGaveWayToGoesAway() async throws {
        let directory = try ShortDirectory()
        defer { directory.remove() }
        // A core that is shutting down: it holds the lock and no longer answers.
        let lock = open(directory.path("inbie.sock.lock"), O_CREAT | O_RDWR, 0o600)
        try #require(lock >= 0)
        defer { close(lock) }
        try #require(flock(lock, LOCK_EX | LOCK_NB) == 0)
        let next = core(in: directory)
        var starts = 0

        try await stopping([next]) {
            let startup = try await next.startUnlessAnswered(
                by: CoreClient(socketPath: directory.path("inbie.sock")),
                onStart: { _ in starts += 1 },
                // The old core lets go once the new one has given way to it.
                onExit: { status in
                    if status == CoreProcess.coreRunningStatus {
                        flock(lock, LOCK_UN)
                    }
                }
            )

            #expect(startup == .answering)
            #expect(next.isRunning)
            #expect(starts > 1)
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
            ],
            output: .nullDevice
        )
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
