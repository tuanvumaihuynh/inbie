import Connect
import Foundation
import InbieMail

/// The mail of a running core. The core routes no mail to Spaces and keeps no labels yet.
public actor ConnectMailStore: MailStore {
    public nonisolated let capabilities: MailStoreCapabilities = []

    private nonisolated let client: CoreClient
    /// What `undo` hands back to the core, by the ID of the move the app holds.
    private var moves: [MailboxMove.ID: Inbie_V1_Move] = [:]

    public init(client: CoreClient) {
        self.client = client
    }

    public func spaces() async throws -> [Space] {
        try await client.config().config.spaces.map(spaceFromProto)
    }

    public func labels() -> [MailLabel] {
        []
    }

    public func identities() async throws -> [Identity] {
        try await client.accounts().map(identityFromProto)
    }

    public func routeCandidates() async throws -> [RouteCandidate] {
        try await identities().map { RouteCandidate(address: $0.address, provider: $0.provider) }
    }

    public func unreadCounts() async throws -> UnreadCounts {
        unreadCountsFromProto(try await client.unreadCounts())
    }

    public func threads(matching query: ThreadQuery, page: ThreadPage.Token?) async throws -> ThreadPage {
        guard let request = listThreadsRequestToProto(query, page: page) else {
            return ThreadPage(threads: [])
        }
        return threadPageFromProto(try await client.listThreads(request))
    }

    public func thread(id: MailThread.ID) async throws -> MailThread {
        do {
            return mailThreadFromProto(try await client.thread(id: id), id: id)
        } catch let error as ConnectError where error.code == .notFound {
            throw MailStoreError.threadNotFound(id)
        }
    }

    public func setSeen(_ isSeen: Bool, for ids: [MailThread.ID]) async throws {
        try await client.setSeen(isSeen, threadIDs: ids)
    }

    public func setFlagged(_ isFlagged: Bool, for ids: [MailThread.ID]) async throws {
        try await client.setFlagged(isFlagged, threadIDs: ids)
    }

    public func archive(_ ids: [MailThread.ID]) async throws -> MailboxMove {
        keep(try await client.archive(threadIDs: ids))
    }

    public func delete(_ ids: [MailThread.ID]) async throws -> MailboxMove {
        keep(try await client.delete(threadIDs: ids))
    }

    public func undo(_ move: MailboxMove) async throws {
        guard let kept = moves[move.id] else {
            throw MailStoreError.moveNotFound
        }
        try await client.undo(kept)
        moves[move.id] = nil
    }

    public func move(_ ids: [MailThread.ID], toSpace spaceID: Space.ID?) throws {
        throw MailStoreError.notSupported
    }

    public func updateLabels(
        of ids: [MailThread.ID],
        adding added: Set<MailLabel.ID>,
        removing removed: Set<MailLabel.ID>
    ) throws {
        throw MailStoreError.notSupported
    }

    public func addSenderRule(labelID: MailLabel.ID, sender: String) throws {
        throw MailStoreError.notSupported
    }

    public func createSpace(_ space: NewSpace) async throws -> Space {
        guard !space.name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            throw MailStoreError.emptySpaceName
        }
        let id = spaceID(fromName: space.name)
        guard !id.isEmpty else {
            throw MailStoreError.unnamableSpace
        }
        // `PutSpace` would replace a Space that has the ID.
        guard try await client.config().config.spaces.allSatisfy({ $0.id != id }) else {
            throw MailStoreError.spaceExists(name: spaceName(fromID: id))
        }
        let created = spaceToProto(space, id: id)
        try await client.putSpace(created)
        return spaceFromProto(created)
    }

    public func send(_ message: OutgoingMessage) async throws -> OutboxMessage {
        let queued = try await client.send(sendRequestToProto(message))
        return outboxMessageFromProto(queued, from: message.from)
    }

    public func reply(_ reply: Reply) async throws -> OutboxMessage {
        let from: String
        if let override = reply.fromOverride {
            from = override
        } else {
            let thread = try await thread(id: reply.threadID)
            guard let answered = thread.messages.first(where: { $0.id == reply.messageID }) else {
                throw MailStoreError.messageNotFound(reply.messageID)
            }
            from = try Identity.sending(as: answered.deliveredTo, among: try await identities()).address
        }
        let queued = try await client.send(sendRequestToProto(reply, from: from))
        return outboxMessageFromProto(queued, from: from)
    }

    public func cancelSend(_ id: OutboxMessage.ID) async throws {
        do {
            try await client.cancelSend(id: id)
        } catch let error as ConnectError where error.code == .failedPrecondition || error.code == .notFound {
            throw MailStoreError.alreadySent
        }
    }

    public nonisolated func outbox() -> AsyncStream<[OutboxMessage]> {
        AsyncStream(bufferingPolicy: .bufferingNewest(1)) { continuation in
            let task = Task {
                for await event in client.events() {
                    if case .outboxChanged(let messages) = event {
                        continuation.yield(await outboxMessages(messages))
                    }
                }
                continuation.finish()
            }
            continuation.onTermination = { _ in task.cancel() }
        }
    }

    public nonisolated func changes() -> AsyncStream<Void> {
        // Changes that come while the app still reloads ask for one more reload, not one each.
        AsyncStream(bufferingPolicy: .bufferingNewest(1)) { continuation in
            let task = Task {
                var feed = ChangeFeed()
                for await event in client.events() where feed.isChange(event) {
                    continuation.yield()
                }
                continuation.finish()
            }
            continuation.onTermination = { _ in task.cancel() }
        }
    }

    private func keep(_ move: Inbie_V1_Move) -> MailboxMove {
        let kept = mailboxMoveFromProto(move)
        if !kept.previousMailboxes.isEmpty {
            moves[kept.id] = move
        }
        return kept
    }

    private func outboxMessages(_ messages: [Inbie_V1_OutboxMessage]) async -> [OutboxMessage] {
        guard !messages.isEmpty else {
            return []
        }
        // The outbox names accounts by ID. Without their addresses the problems still show.
        let accounts = (try? await client.accounts()) ?? []
        return messages.map { message in
            outboxMessageFromProto(message, from: accounts.first { $0.id == message.accountID }?.email ?? "")
        }
    }
}
