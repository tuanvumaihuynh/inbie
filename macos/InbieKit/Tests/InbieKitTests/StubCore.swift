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

/// The request a stream was opened with, out of its envelope.
func streamed<Request: SwiftProtobuf.Message>(to path: String, of server: StubServer) throws -> Request {
    let request = try #require(server.requests.first { $0.uri == path })
    return try Request(serializedBytes: request.body.dropFirst(5))
}

/// A Connect stream that sends `messages`, then ends with `error` when there is one.
func streamOf(_ messages: [some SwiftProtobuf.Message], error: (code: String, message: String)? = nil) throws
    -> StubServer.Response
{
    let end =
        error.map { #"{"error":{"code":"\#($0.code)","message":"\#($0.message)"}}"# } ?? "{}"
    return .init(
        contentType: "application/connect+proto",
        chunks: try messages.map { envelope(try $0.serializedData()) } + [envelope(Data(end.utf8), flags: 0b10)]
    )
}

/// Runs `body` against a store whose core answers `routes`, keeping attachments in a folder of its own.
func withMailStore(
    _ routes: [String: StubServer.Response],
    _ body: (StubServer, ConnectMailStore, URL) async throws -> Void
) async throws {
    let attachments = FileManager.default.temporaryDirectory.appending(
        path: "InbieKitTests-\(UUID().uuidString)", directoryHint: .isDirectory)
    defer { try? FileManager.default.removeItem(at: attachments) }
    try await withStubCore(routes) { server, client in
        try await body(server, ConnectMailStore(client: client, attachmentsDirectory: attachments), attachments)
    }
}
