import Connect
import Foundation
import SwiftProtobuf
import Testing

@testable import InbieKit

@Suite(.timeLimit(.minutes(1)))
struct UnixSocketHTTPClientTests {
    @Test func unaryCallSendsAndReadsOneMessage() async throws {
        let answer = Inbie_V1_GetVersionResponse.with { $0.version = "v1.2.3" }

        try await withStubServer(.init(contentType: "application/proto", chunks: [try answer.serializedData()])) {
            server, client in
            let version = try await client.version()

            #expect(version == answer)
            let request = try #require(server.requests.first)
            #expect(request.uri == "/inbie.v1.CoreService/GetVersion")
            #expect(request.headers["Content-Type"] == ["application/proto"])
            #expect(request.headers["Connect-Protocol-Version"] == ["1"])
            #expect(try Inbie_V1_GetVersionRequest(serializedBytes: request.body) == .init())
        }
    }

    @Test func unaryCallReportsTheServerError() async throws {
        let response = StubServer.Response(
            status: .badRequest,
            contentType: "application/json",
            chunks: [Data(#"{"code":"invalid_argument","message":"bad color"}"#.utf8)]
        )

        try await withStubServer(response) { _, client in
            let error = await #expect(throws: ConnectError.self) {
                try await client.putSpace(.init())
            }

            #expect(error?.code == .invalidArgument)
            #expect(error?.message == "bad color")
        }
    }

    @Test func serverStreamDecodesEnvelopesSplitAcrossChunks() async throws {
        let first = response(path: "/one")
        let second = response(path: "/two")
        let messages = try envelope(first.serializedData()) + envelope(second.serializedData())
        let end = envelope(Data("{}".utf8), flags: 0b10)
        let stub = StubServer.Response(
            contentType: "application/connect+proto",
            chunks: [messages.prefix(3), messages.dropFirst(3), end]
        )

        try await withStubServer(stub) { server, client in
            let events = await take(3, from: client)

            #expect(
                events == [
                    .configLoaded(first.configLoaded),
                    .configLoaded(second.configLoaded),
                    .disconnected(reason: nil),
                ])
            let request = try #require(server.requests.first)
            #expect(request.uri == "/inbie.v1.EventService/StreamEvents")
            #expect(request.headers["Content-Type"] == ["application/connect+proto"])
            #expect(request.body == envelope(try Inbie_V1_StreamEventsRequest().serializedData()))
        }
    }

    /// How many bytes are missing from the end of the second message: none, so only the end
    /// message is missing, or some, so the body stops inside an envelope.
    @Test(arguments: [0, 3])
    func serverStreamWithoutAnEndMessageFails(missing: Int) async throws {
        let first = response(path: "/one")
        let second = response(path: "/two")
        let messages = try envelope(first.serializedData()) + envelope(second.serializedData())
        let stub = StubServer.Response(contentType: "application/connect+proto", chunks: [messages.dropLast(missing)])
        var expected: [CoreEvent] = [.configLoaded(first.configLoaded)]
        if missing == 0 {
            expected.append(.configLoaded(second.configLoaded))
        }
        expected.append(.disconnected(reason: "The response ended before the call completed"))

        try await withStubServer(stub) { _, client in
            #expect(await take(expected.count, from: client) == expected)
        }
    }

    @Test func reconnectingClosesAStreamThatConnectRejected() async throws {
        let stub = StubServer.Response(contentType: "text/plain", chunks: [Data("not Connect".utf8)], ends: false)

        try await withStubServer(stub) { server, client in
            var events = client.events().makeAsyncIterator()
            guard case .disconnected = await events.next() else {
                Issue.record("expected a disconnected event")
                return
            }

            let closed = try await eventually { server.closedConnections.contains(0) }

            #expect(closed, "the rejected stream's connection is still open")
            _ = await events.next()
            #expect(server.requests.count >= 2)
        }
    }

    @Test func callsFailAsUnavailableWithoutACore() async throws {
        let directory = try ShortDirectory()
        defer { directory.remove() }
        let client = CoreClient(socketPath: directory.path("missing.sock"))

        let error = await #expect(throws: ConnectError.self) {
            try await client.version()
        }
        #expect(error?.code == .unavailable)

        var events = client.events().makeAsyncIterator()
        guard case .disconnected(let reason) = await events.next() else {
            Issue.record("expected a disconnected event")
            return
        }
        #expect(reason == "Cannot reach the core at \(directory.path("missing.sock")): No such file or directory")
    }

    /// Runs `body` against a stub server, which is stopped even when `body` throws.
    private func withStubServer(
        _ response: StubServer.Response,
        _ body: (StubServer, CoreClient) async throws -> Void
    ) async throws {
        let directory = try ShortDirectory()
        defer { directory.remove() }
        let socketPath = directory.path("stub.sock")
        let server = try await StubServer(socketPath: socketPath, response: response)

        do {
            try await body(server, CoreClient(socketPath: socketPath))
        } catch {
            try? await server.stop()
            throw error
        }
        try await server.stop()
    }

    private func take(_ count: Int, from client: CoreClient) async -> [CoreEvent] {
        var events: [CoreEvent] = []
        for await event in client.events() {
            events.append(event)
            if events.count == count {
                break
            }
        }
        return events
    }

    private func response(path: String) -> Inbie_V1_StreamEventsResponse {
        .with { $0.configLoaded = .with { $0.path = path } }
    }

    private func envelope(_ message: Data, flags: UInt8 = 0) -> Data {
        var data = Data([flags])
        withUnsafeBytes(of: UInt32(message.count).bigEndian) { data.append(contentsOf: $0) }
        data.append(message)
        return data
    }
}
