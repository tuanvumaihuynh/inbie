import Connect
import Foundation

public enum CoreEvent: Sendable, Equatable {
    case configLoaded(Inbie_V1_ConfigLoaded)
    /// The event stream ended or could not start. The client keeps trying.
    case disconnected(reason: String?)
}

/// A client of the core's API on its Unix socket.
public struct CoreClient: Sendable {
    /// `~/Library/Application Support/Inbie/inbie.sock`, where the core listens when no
    /// socket is given.
    public static var defaultSocketPath: String {
        URL.applicationSupportDirectory.appending(path: "Inbie/inbie.sock").path(percentEncoded: false)
    }

    private static let firstRetryDelay = Duration.milliseconds(200)
    private static let longestRetryDelay = Duration.seconds(2)

    public let socketPath: String

    private let coreService: Inbie_V1_CoreServiceClient
    private let configService: Inbie_V1_ConfigServiceClient
    private let eventService: Inbie_V1_EventServiceClient

    public init(socketPath: String = CoreClient.defaultSocketPath, timeout: TimeInterval = 5) {
        self.socketPath = socketPath

        let httpClient = UnixSocketHTTPClient(socketPath: socketPath)
        // The host only fills in the request's URL; every request goes to the socket.
        let host = "http://inbie"
        let unary = ProtocolClient(
            httpClient: httpClient,
            config: ProtocolClientConfig(host: host, codec: ProtoCodec(), timeout: timeout)
        )
        // A timeout would end the event stream, which stays open as long as the app does.
        let streaming = ProtocolClient(
            httpClient: httpClient,
            config: ProtocolClientConfig(host: host, codec: ProtoCodec())
        )

        coreService = Inbie_V1_CoreServiceClient(client: unary)
        configService = Inbie_V1_ConfigServiceClient(client: unary)
        eventService = Inbie_V1_EventServiceClient(client: streaming)
    }

    public func version() async throws -> Inbie_V1_GetVersionResponse {
        try await coreService.getVersion(request: .init()).result.get()
    }

    public func config() async throws -> Inbie_V1_GetConfigResponse {
        try await configService.getConfig(request: .init()).result.get()
    }

    public func putSpace(_ space: Inbie_V1_Space) async throws {
        let request = Inbie_V1_PutSpaceRequest.with { $0.space = space }
        _ = try await configService.putSpace(request: request).result.get()
    }

    /// The core's events, for as long as the stream is read. When the connection ends, it
    /// yields `disconnected` and connects again after a short backoff.
    public func events() -> AsyncStream<CoreEvent> {
        AsyncStream { continuation in
            let task = Task {
                var delay = Self.firstRetryDelay

                while !Task.isCancelled {
                    let reason = await readEvents { event in
                        delay = Self.firstRetryDelay
                        continuation.yield(event)
                    }
                    if Task.isCancelled {
                        break
                    }

                    continuation.yield(.disconnected(reason: reason))
                    try? await Task.sleep(for: delay)
                    delay = min(delay * 2, Self.longestRetryDelay)
                }

                continuation.finish()
            }

            continuation.onTermination = { _ in task.cancel() }
        }
    }

    /// Reads one event stream to its end and returns why it failed, if it did.
    private func readEvents(_ receive: (CoreEvent) -> Void) async -> String? {
        let stream = eventService.streamEvents()
        // Connect can complete a stream it rejects while the response is still open.
        defer { stream.cancel() }

        return await withTaskCancellationHandler {
            do {
                try stream.send(.init())
            } catch {
                return error.localizedDescription
            }

            for await result in stream.results() {
                switch result {
                case .headers:
                    break
                case .message(let response):
                    if case .configLoaded(let loaded) = response.event {
                        receive(.configLoaded(loaded))
                    }
                case .complete(_, let error, _):
                    return error?.localizedDescription
                }
            }

            return nil
        } onCancel: {
            stream.cancel()
        }
    }
}
