import Foundation
import NIOConcurrencyHelpers
import NIOCore
import NIOHTTP1
import NIOPosix

/// An HTTP/1.1 server on a Unix socket that records one kind of request and gives one answer.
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
    }

    private let channel: any Channel
    private let received: NIOLockedValueBox<[Request]>

    var requests: [Request] {
        received.withLockedValue { $0 }
    }

    init(socketPath: String, response: Response) async throws {
        let received = NIOLockedValueBox<[Request]>([])
        self.received = received

        channel = try await ServerBootstrap(group: MultiThreadedEventLoopGroup.singleton)
            .childChannelInitializer { channel in
                channel.eventLoop.makeCompletedFuture {
                    try channel.pipeline.syncOperations.configureHTTPServerPipeline()
                    try channel.pipeline.syncOperations.addHandler(Handler(response: response, received: received))
                }
            }
            .bind(unixDomainSocketPath: socketPath)
            .get()
    }

    func stop() async throws {
        try await channel.close()
    }

    private final class Handler: ChannelInboundHandler {
        typealias InboundIn = HTTPServerRequestPart
        typealias OutboundOut = HTTPServerResponsePart

        private let response: Response
        private let received: NIOLockedValueBox<[Request]>
        private var request = Request()

        init(response: Response, received: NIOLockedValueBox<[Request]>) {
            self.response = response
            self.received = received
        }

        func channelRead(context: ChannelHandlerContext, data: NIOAny) {
            switch unwrapInboundIn(data) {
            case .head(let head):
                request = Request(uri: head.uri, headers: head.headers)
            case .body(let buffer):
                request.body.append(contentsOf: buffer.readableBytesView)
            case .end:
                let request = request
                received.withLockedValue { $0.append(request) }

                let headers: HTTPHeaders = ["Content-Type": response.contentType, "Connection": "close"]
                let head = HTTPResponseHead(version: .http1_1, status: response.status, headers: headers)
                context.write(wrapOutboundOut(.head(head)), promise: nil)
                for chunk in response.chunks {
                    context.writeAndFlush(wrapOutboundOut(.body(.byteBuffer(ByteBuffer(bytes: chunk)))), promise: nil)
                }
                context.writeAndFlush(wrapOutboundOut(.end(nil)), promise: nil)
            }
        }
    }
}
