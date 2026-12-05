import Foundation
import NIOConcurrencyHelpers
import NIOCore
import NIOHTTP1
import NIOPosix

/// An HTTP/1.1 server on a Unix socket that records requests and answers each by its path.
final class StubServer: Sendable {
    struct Request: Sendable {
        var uri = ""
        var headers = HTTPHeaders()
        var body = Data()
    }

    struct Response: Sendable {
        var status = HTTPResponseStatus.ok
        var contentType: String
        /// Each chunk is written and flushed on its own.
        var chunks: [Data]
        /// Whether the body is ended after the chunks, or left open.
        var ends = true
    }

    private struct Log: Sendable {
        var requests: [Request] = []
        /// The indexes in `requests` of those whose connection has closed.
        var closed: Set<Int> = []
    }

    private let channel: any Channel
    private let accepted: NIOLockedValueBox<[any Channel]>
    private let log: NIOLockedValueBox<Log>

    var requests: [Request] {
        log.withLockedValue { $0.requests }
    }

    var closedConnections: Set<Int> {
        log.withLockedValue { $0.closed }
    }

    /// `routes` answer their paths, and `response` every other one.
    init(socketPath: String, response: Response, routes: [String: Response] = [:]) async throws {
        let log = NIOLockedValueBox(Log())
        self.log = log
        let accepted = NIOLockedValueBox<[any Channel]>([])
        self.accepted = accepted

        channel = try await ServerBootstrap(group: MultiThreadedEventLoopGroup.singleton)
            .childChannelInitializer { channel in
                accepted.withLockedValue { $0.append(channel) }
                return channel.eventLoop.makeCompletedFuture {
                    // The pipelining assistance stops reading while an answer is open, so the
                    // server would not see the client close the connection.
                    try channel.pipeline.syncOperations.configureHTTPServerPipeline(withPipeliningAssistance: false)
                    try channel.pipeline.syncOperations.addHandler(
                        Handler(response: response, routes: routes, log: log))
                }
            }
            .bind(unixDomainSocketPath: socketPath)
            .get()
    }

    /// Stops listening, then closes every connection that was accepted.
    func stop() async throws {
        try await channel.close()
        for connection in accepted.withLockedValue({ $0 }) {
            // Closing a connection the client already closed fails, and that is fine.
            connection.close(promise: nil)
            try await connection.closeFuture.get()
        }
    }

    private final class Handler: ChannelInboundHandler {
        typealias InboundIn = HTTPServerRequestPart
        typealias OutboundOut = HTTPServerResponsePart

        private let response: Response
        private let routes: [String: Response]
        private let log: NIOLockedValueBox<Log>
        private var request = Request()
        private var index: Int?

        init(response: Response, routes: [String: Response], log: NIOLockedValueBox<Log>) {
            self.response = response
            self.routes = routes
            self.log = log
        }

        func channelInactive(context: ChannelHandlerContext) {
            if let index {
                log.withLockedValue { _ = $0.closed.insert(index) }
            }
            context.fireChannelInactive()
        }

        func channelRead(context: ChannelHandlerContext, data: NIOAny) {
            switch unwrapInboundIn(data) {
            case .head(let head):
                request = Request(uri: head.uri, headers: head.headers)
            case .body(let buffer):
                request.body.append(contentsOf: buffer.readableBytesView)
            case .end:
                let request = request
                index = log.withLockedValue { log in
                    log.requests.append(request)
                    return log.requests.count - 1
                }

                let response = routes[request.uri] ?? response
                let headers: HTTPHeaders = ["Content-Type": response.contentType, "Connection": "close"]
                let head = HTTPResponseHead(version: .http1_1, status: response.status, headers: headers)
                context.write(wrapOutboundOut(.head(head)), promise: nil)
                for chunk in response.chunks {
                    context.writeAndFlush(wrapOutboundOut(.body(.byteBuffer(ByteBuffer(bytes: chunk)))), promise: nil)
                }
                if response.ends {
                    context.writeAndFlush(wrapOutboundOut(.end(nil)), promise: nil)
                }
            }
        }
    }
}
