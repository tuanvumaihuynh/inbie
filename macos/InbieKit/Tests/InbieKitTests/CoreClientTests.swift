import Foundation
import Testing

@testable import InbieKit

private let coreBinary = URL(filePath: #filePath)
    .appending(path: "../../../../../bin/inbie")
    .standardizedFileURL

private let coreBinaryExists = FileManager.default.isExecutableFile(atPath: coreBinary.path(percentEncoded: false))
private let missingBinary: Comment = "bin/inbie is missing: run `task build` at the repository root first"

@Suite(.timeLimit(.minutes(1)))
struct CoreClientTests {
    @Test(.enabled(if: coreBinaryExists, missingBinary))
    func readsAndWritesTheConfigOfARunningCore() async throws {
        let directory = try ShortDirectory()
        defer { directory.remove() }
        var core = core(in: directory)
        try core.start()
        defer { core.stop() }
        let client = CoreClient(socketPath: directory.path("inbie.sock"))
        var events = client.events().makeAsyncIterator()

        let first = try #require(await nextConfig(&events))
        #expect(first.config.spaces.isEmpty)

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

        core.stop()
        #expect(!core.isRunning)
        var event = await events.next()
        while case .configLoaded = event {
            event = await events.next()
        }
        guard case .disconnected = event else {
            Issue.record("expected a disconnected event")
            return
        }

        core = self.core(in: directory)
        try core.start()
        let restarted = try #require(await nextConfig(&events))
        #expect(restarted.config.spaces == [space])
    }

    @Test(.enabled(if: coreBinaryExists, missingBinary))
    func secondCoreOnTheSocketGivesWay() async throws {
        let directory = try ShortDirectory()
        defer { directory.remove() }
        let first = core(in: directory)
        try first.start()
        defer { first.stop() }
        let client = CoreClient(socketPath: directory.path("inbie.sock"))
        #expect(await eventually { (try? await client.version()) != nil })

        let second = core(in: directory)
        try second.start()
        defer { second.stop() }

        #expect(await eventually { !second.isRunning })
        #expect(second.gaveWayToAnotherCore)
        second.stop()
        #expect(first.isRunning)
        _ = try await client.version()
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
        while let event = await events.next() {
            if case .configLoaded(let loaded) = event {
                return loaded
            }
        }
        return nil
    }
}
