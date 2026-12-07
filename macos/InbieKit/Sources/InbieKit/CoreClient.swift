import Connect
import Foundation

public enum CoreEvent: Sendable, Equatable {
    case configLoaded(Inbie_V1_ConfigLoaded)
    case syncProgress(Inbie_V1_SyncProgress)
    /// The IDs of the threads whose mail changed.
    case threadsChanged([String])
    /// Every message the outbox holds.
    case outboxChanged([Inbie_V1_OutboxMessage])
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
    /// `GetThread` first fetches the bodies that are not downloaded yet.
    private static let shortestFetchTimeout: TimeInterval = 30
    /// `AddAccount` first logs in to both of the account's servers, and the core waits a minute
    /// for a server that does not answer. `RemoveAccount` deletes all the account's mail.
    private static let shortestAccountWriteTimeout: TimeInterval = 150

    public let socketPath: String

    private let coreService: Inbie_V1_CoreServiceClient
    private let configService: Inbie_V1_ConfigServiceClient
    private let eventService: Inbie_V1_EventServiceClient
    private let mailService: Inbie_V1_MailServiceClient
    private let fetchingMailService: Inbie_V1_MailServiceClient
    private let accountService: Inbie_V1_AccountServiceClient
    private let writingAccountService: Inbie_V1_AccountServiceClient

    public init(socketPath: String = CoreClient.defaultSocketPath, timeout: TimeInterval = 5) {
        self.socketPath = socketPath

        let httpClient = UnixSocketHTTPClient(socketPath: socketPath)
        // The host only fills in the request's URL; every request goes to the socket.
        let host = "http://inbie"
        let unary = ProtocolClient(
            httpClient: httpClient,
            config: ProtocolClientConfig(host: host, codec: ProtoCodec(), timeout: timeout)
        )
        let fetching = ProtocolClient(
            httpClient: httpClient,
            config: ProtocolClientConfig(
                host: host, codec: ProtoCodec(), timeout: max(timeout, Self.shortestFetchTimeout))
        )
        let writingAccounts = ProtocolClient(
            httpClient: httpClient,
            config: ProtocolClientConfig(
                host: host, codec: ProtoCodec(), timeout: max(timeout, Self.shortestAccountWriteTimeout))
        )
        // A timeout would end the event stream, which stays open as long as the app does.
        let streaming = ProtocolClient(
            httpClient: httpClient,
            config: ProtocolClientConfig(host: host, codec: ProtoCodec())
        )

        coreService = Inbie_V1_CoreServiceClient(client: unary)
        configService = Inbie_V1_ConfigServiceClient(client: unary)
        eventService = Inbie_V1_EventServiceClient(client: streaming)
        mailService = Inbie_V1_MailServiceClient(client: unary)
        fetchingMailService = Inbie_V1_MailServiceClient(client: fetching)
        accountService = Inbie_V1_AccountServiceClient(client: unary)
        writingAccountService = Inbie_V1_AccountServiceClient(client: writingAccounts)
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

    public func accounts() async throws -> [Inbie_V1_Account] {
        try await accountService.listAccounts(request: .init()).result.get().accounts
    }

    public func addAccount(_ request: Inbie_V1_AddAccountRequest) async throws -> Inbie_V1_Account {
        try await writingAccountService.addAccount(request: request).result.get().account
    }

    public func removeAccount(id: String) async throws {
        let request = Inbie_V1_RemoveAccountRequest.with { $0.id = id }
        _ = try await writingAccountService.removeAccount(request: request).result.get()
    }

    public func listThreads(_ request: Inbie_V1_ListThreadsRequest) async throws -> Inbie_V1_ListThreadsResponse {
        try await mailService.listThreads(request: request).result.get()
    }

    public func thread(id: String) async throws -> Inbie_V1_GetThreadResponse {
        let request = Inbie_V1_GetThreadRequest.with { $0.id = id }
        return try await fetchingMailService.getThread(request: request).result.get()
    }

    public func unreadCounts() async throws -> Inbie_V1_GetUnreadCountsResponse {
        try await mailService.getUnreadCounts(request: .init()).result.get()
    }

    public func setSeen(_ isSeen: Bool, threadIDs: [String]) async throws {
        let request = Inbie_V1_SetSeenRequest.with {
            $0.threadIds = threadIDs
            $0.seen = isSeen
        }
        _ = try await mailService.setSeen(request: request).result.get()
    }

    public func setFlagged(_ isFlagged: Bool, threadIDs: [String]) async throws {
        let request = Inbie_V1_SetFlaggedRequest.with {
            $0.threadIds = threadIDs
            $0.flagged = isFlagged
        }
        _ = try await mailService.setFlagged(request: request).result.get()
    }

    public func archive(threadIDs: [String]) async throws -> Inbie_V1_Move {
        let request = Inbie_V1_ArchiveRequest.with { $0.threadIds = threadIDs }
        return try await mailService.archive(request: request).result.get().move
    }

    public func delete(threadIDs: [String]) async throws -> Inbie_V1_Move {
        let request = Inbie_V1_DeleteRequest.with { $0.threadIds = threadIDs }
        return try await mailService.delete(request: request).result.get().move
    }

    public func undo(_ move: Inbie_V1_Move) async throws {
        let request = Inbie_V1_UndoRequest.with { $0.move = move }
        _ = try await mailService.undo(request: request).result.get()
    }

    public func send(_ request: Inbie_V1_SendRequest) async throws -> Inbie_V1_OutboxMessage {
        try await mailService.send(request: request).result.get().message
    }

    public func cancelSend(id: String) async throws {
        let request = Inbie_V1_CancelSendRequest.with { $0.id = id }
        _ = try await mailService.cancelSend(request: request).result.get()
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
                    switch response.event {
                    case .configLoaded(let loaded):
                        receive(.configLoaded(loaded))
                    case .syncProgress(let progress):
                        receive(.syncProgress(progress))
                    case .threadsChanged(let changed):
                        receive(.threadsChanged(changed.threadIds))
                    case .outboxChanged(let changed):
                        receive(.outboxChanged(changed.messages))
                    case .accountStatusChanged, nil:
                        break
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
