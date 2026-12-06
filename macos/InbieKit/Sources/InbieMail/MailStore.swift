public protocol MailStore: Sendable {
    var capabilities: MailStoreCapabilities { get }

    func spaces() async throws -> [Space]
    func labels() async throws -> [MailLabel]
    func identities() async throws -> [Identity]
    func routeCandidates() async throws -> [RouteCandidate]
    func unreadCounts() async throws -> UnreadCounts
    /// The first page when `page` is nil, then the page its token starts.
    func threads(matching query: ThreadQuery, page: ThreadPage.Token?) async throws -> ThreadPage
    func thread(id: MailThread.ID) async throws -> MailThread

    /// Marking as seen covers the whole thread. Marking as unseen marks the latest received message.
    func setSeen(_ isSeen: Bool, for ids: [MailThread.ID]) async throws
    /// Flagging marks the latest received message. Unflagging covers the whole thread.
    func setFlagged(_ isFlagged: Bool, for ids: [MailThread.ID]) async throws
    func archive(_ ids: [MailThread.ID]) async throws -> MailboxMove
    func delete(_ ids: [MailThread.ID]) async throws -> MailboxMove
    func undo(_ move: MailboxMove) async throws
    func move(_ ids: [MailThread.ID], toSpace spaceID: Space.ID?) async throws
    func updateLabels(
        of ids: [MailThread.ID],
        adding added: Set<MailLabel.ID>,
        removing removed: Set<MailLabel.ID>
    ) async throws
    func addSenderRule(labelID: MailLabel.ID, sender: String) async throws

    func createSpace(_ space: NewSpace) async throws -> Space
    /// The message waits in the outbox until it leaves.
    func send(_ message: OutgoingMessage) async throws -> OutboxMessage
    func reply(_ reply: Reply) async throws -> OutboxMessage
    /// Takes a message out of the outbox. Throws `MailStoreError.alreadySent` once it is leaving.
    func cancelSend(_ id: OutboxMessage.ID) async throws

    /// Every message the outbox holds: first as it is now, then after each change.
    func outbox() -> AsyncStream<[OutboxMessage]>
    func changes() -> AsyncStream<Void>
}
