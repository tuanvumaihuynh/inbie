import Foundation
import Testing

@testable import InbieKit

private let coreBinary = URL(filePath: #filePath)
    .appending(path: "../../../../../bin/inbie")
    .standardizedFileURL

@Suite struct CoreClientTests {
    @Test(
        .enabled(
            if: FileManager.default.isExecutableFile(atPath: coreBinary.path(percentEncoded: false)),
            "bin/inbie is missing: run `task build` at the repository root first"
        ),
        .timeLimit(.minutes(1))
    )
    func readsAndWritesTheConfigOfARunningCore() async throws {
        let directory = try ShortDirectory()
        defer { directory.remove() }
        var core = try startCore(in: directory)
        defer { core.terminate() }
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

        core.terminate()
        core.waitUntilExit()
        var event = await events.next()
        while case .configLoaded = event {
            event = await events.next()
        }
        guard case .disconnected = event else {
            Issue.record("expected a disconnected event")
            return
        }

        core = try startCore(in: directory)
        let restarted = try #require(await nextConfig(&events))
        #expect(restarted.config.spaces == [space])
    }

    private func startCore(in directory: ShortDirectory) throws -> Process {
        let process = Process()
        process.executableURL = coreBinary
        process.arguments = [
            "server", "run",
            "--socket", directory.path("inbie.sock"),
            "--config", directory.path("config.toml"),
        ]
        process.standardOutput = FileHandle.nullDevice
        process.standardError = FileHandle.nullDevice
        try process.run()
        return process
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
