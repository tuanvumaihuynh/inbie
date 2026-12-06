import Foundation
import SwiftProtobuf
import Testing

@testable import InbieKit

func ok(_ message: some SwiftProtobuf.Message) throws -> StubServer.Response {
    .init(contentType: "application/proto", chunks: [try message.serializedData()])
}

func failure(_ code: String, _ message: String) -> StubServer.Response {
    .init(
        status: .badRequest,
        contentType: "application/json",
        chunks: [Data(#"{"code":"\#(code)","message":"\#(message)"}"#.utf8)]
    )
}

func sent<Request: SwiftProtobuf.Message>(to path: String, of server: StubServer) throws -> Request {
    let request = try #require(server.requests.first { $0.uri == path })
    return try Request(serializedBytes: request.body)
}

/// Runs `body` against a client of a core that answers `routes`, and stops the server also when
/// `body` throws.
func withStubCore(
    _ routes: [String: StubServer.Response],
    _ body: (StubServer, CoreClient) async throws -> Void
) async throws {
    let directory = try ShortDirectory()
    defer { directory.remove() }
    let socketPath = directory.path("stub.sock")
    let unknown = StubServer.Response(status: .notFound, contentType: "text/plain", chunks: [])
    let server = try await StubServer(socketPath: socketPath, response: unknown, routes: routes)

    do {
        try await body(server, CoreClient(socketPath: socketPath))
    } catch {
        try? await server.stop()
        throw error
    }
    try await server.stop()
}
