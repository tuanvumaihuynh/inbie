import Connect
import Foundation
import NIOCore
import NIOHTTP1
import NIOPosix

/// Runs Connect's unary and server-streaming calls over HTTP/1.1 on a Unix socket, one
/// connection per call.
///
/// A stream's request body is sent whole once the caller closes it, so calls that expect
/// an answer while they are still sending are not supported.
public struct UnixSocketHTTPClient: HTTPClientInterface {
    private let socketPath: String

    public init(socketPath: String) {
        self.socketPath = socketPath
    }

    public func unary(
        request: HTTPRequest<Data?>,
        onMetrics: @escaping @Sendable (HTTPMetrics) -> Void,
        onResponse: @escaping @Sendable (HTTPResponse) -> Void
    ) -> Cancelable {
        let task = Task {
            var status: Int?
            var headers: Headers = [:]
            var message = Data()

            do {
                let trailers = try await exchange(request, body: request.message ?? Data()) { head in
                    status = Int(head.status.code)
                    headers = Headers(head.headers)
                } onBody: { chunk in
                    message.append(chunk)
                }

                onResponse(
                    HTTPResponse(
                        code: status.map { Code.fromHTTPStatus($0) } ?? .unknown,
                        headers: headers,
                        message: message,
                        trailers: trailers,
                        error: nil,
                        tracingInfo: status.map { .init(httpStatus: $0) }
                    )
                )
            } catch {
                let failure = connectError(from: error)
                onResponse(
                    HTTPResponse(
                        code: failure.code,
                        headers: headers,
                        message: nil,
                        trailers: [:],
                        error: failure,
                        tracingInfo: status.map { .init(httpStatus: $0) }
                    )
                )
            }
        }

        return Cancelable { task.cancel() }
    }

    public func stream(
        request: HTTPRequest<Data?>,
        responseCallbacks: ResponseCallbacks
    ) -> RequestCallbacks<Data> {
        let (chunks, continuation) = AsyncStream.makeStream(of: Data.self)
        let task = Task {
            var body = Data()
            for await chunk in chunks {
                body.append(chunk)
            }

            var code = Code.unknown
            do {
                try Task.checkCancellation()

                let trailers = try await exchange(request, body: body) { head in
                    code = .fromHTTPStatus(Int(head.status.code))
                    responseCallbacks.receiveResponseHeaders(Headers(head.headers))
                } onBody: { chunk in
                    responseCallbacks.receiveResponseData(chunk)
                }

                if code == .ok {
                    // Connect ends a call with a message of its own, and ignores this close
                    // once it has read that message. Otherwise the answer was cut short.
                    let failure = ConnectError(
                        code: .internalError, message: "The response ended before the call completed")
                    responseCallbacks.receiveClose(failure.code, trailers, failure)
                } else {
                    responseCallbacks.receiveClose(code, trailers, nil)
                }
            } catch {
                let failure = connectError(from: error)
                responseCallbacks.receiveClose(failure.code, [:], failure)
            }
        }

        return RequestCallbacks(
            cancel: { task.cancel() },
            sendData: { continuation.yield($0) },
            sendClose: { continuation.finish() }
        )
    }

    /// Sends one request on a new connection and reads its response to the end, returning
    /// the trailers.
    private func exchange(
        _ request: HTTPRequest<Data?>,
        body: Data,
        onHead: (HTTPResponseHead) -> Void,
        onBody: (Data) -> Void
    ) async throws -> Trailers {
        let channel = try await ClientBootstrap(group: MultiThreadedEventLoopGroup.singleton)
            .connect(unixDomainSocketPath: socketPath) { channel in
                channel.eventLoop.makeCompletedFuture {
                    try channel.pipeline.syncOperations.addHTTPClientHandlers()
                    return try NIOAsyncChannel<HTTPClientResponsePart, HTTPClientRequestPart>(
                        wrappingChannelSynchronously: channel
                    )
                }
            }

        return try await channel.executeThenClose { inbound, outbound in
            try Task.checkCancellation()
            try await outbound.write(.head(requestHead(request, contentLength: body.count)))
            try await outbound.write(.body(.byteBuffer(ByteBuffer(bytes: body))))
            try await outbound.write(.end(nil))

            for try await part in inbound {
                switch part {
                case .head(let head):
                    onHead(head)
                case .body(let buffer):
                    onBody(Data(buffer.readableBytesView))
                case .end(let trailers):
                    return trailers.map { Headers($0) } ?? [:]
                }
            }

            throw ConnectError(code: .unavailable, message: "The core closed the connection")
        }
    }

    private func requestHead(_ request: HTTPRequest<Data?>, contentLength: Int) -> HTTPRequestHead {
        var headers = HTTPHeaders()
        headers.add(name: "Host", value: request.url.host() ?? "localhost")
        headers.add(name: "Connection", value: "close")
        headers.add(name: "Content-Length", value: String(contentLength))
        for (name, values) in request.headers {
            headers.add(name: name, value: values.joined(separator: ","))
        }

        var uri = request.url.path()
        if let query = request.url.query() {
            uri += "?" + query
        }

        let method: NIOHTTP1.HTTPMethod =
            switch request.method {
            case .get: .GET
            case .post: .POST
            }

        return HTTPRequestHead(version: .http1_1, method: method, uri: uri, headers: headers)
    }

    private func connectError(from error: any Error) -> ConnectError {
        if Task.isCancelled {
            return .canceled()
        }

        if let error = error as? ConnectError {
            return error
        }

        // IOError's own description names the system call and has an unbalanced parenthesis.
        let cause = (error as? IOError).map { String(cString: strerror($0.errnoCode)) } ?? "\(error)"

        return ConnectError(
            code: .unavailable,
            message: "Cannot reach the core at \(socketPath): \(cause)",
            exception: error
        )
    }
}

extension Headers {
    fileprivate init(_ headers: HTTPHeaders) {
        self = headers.reduce(into: [:]) { result, header in
            let values = header.value.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }
            result[header.name.lowercased(), default: []].append(contentsOf: values)
        }
    }
}
