import Connect
import Foundation
import SwiftProtobuf
import Testing

@testable import InbieKit

@Suite struct UnixSocketHTTPClientTests {
    @Test func unaryCallSendsAndReadsOneMessage() async throws {
        let directory = try ShortDirectory()
        defer { directory.remove() }

        let answer = Inbie_V1_GetVersionResponse.with { $0.version = "v1.2.3" }
        let server = try await StubServer(
            socketPath: directory.path("stub.sock"),
            response: .init(contentType: "application/proto", chunks: [try answer.serializedData()])
        )

        let version = try await CoreClient(socketPath: directory.path("stub.sock")).version()

        #expect(version == answer)
        let request = try #require(server.requests.first)
        #expect(request.uri == "/inbie.v1.CoreService/GetVersion")
        #expect(request.headers["Content-Type"] == ["application/proto"])
        #expect(request.headers["Connect-Protocol-Version"] == ["1"])
        #expect(try Inbie_V1_GetVersionRequest(serializedBytes: request.body) == .init())
        try await server.stop()
    }

    @Test func unaryCallReportsTheServerError() async throws {
        let directory = try ShortDirectory()
        defer { directory.remove() }

        let server = try await StubServer(
            socketPath: directory.path("stub.sock"),
            response: .init(
                status: .badRequest,
                contentType: "application/json",
                chunks: [Data(#"{"code":"invalid_argument","message":"bad color"}"#.utf8)]
            )
        )

        let error = await #expect(throws: ConnectError.self) {
            try await CoreClient(socketPath: directory.path("stub.sock")).putSpace(.init())
        }

        #expect(error?.code == .invalidArgument)
        #expect(error?.message == "bad color")
        try await server.stop()
    }

    @Test func serverStreamDecodesEnvelopesSplitAcrossChunks() async throws {
        let directory = try ShortDirectory()
        defer { directory.remove() }

        let first = response(path: "/one")
        let second = response(path: "/two")
        let messages = try envelope(first.serializedData()) + envelope(second.serializedData())
        let end = envelope(Data("{}".utf8), flags: 0b10)
        let server = try await StubServer(
            socketPath: directory.path("stub.sock"),
            response: .init(
                contentType: "application/connect+proto",
                chunks: [messages.prefix(3), messages.dropFirst(3), end]
            )
        )

        var events: [CoreEvent] = []
        for await event in CoreClient(socketPath: directory.path("stub.sock")).events() {
            events.append(event)
            if events.count == 3 {
                break
            }
        }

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
        try await server.stop()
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
