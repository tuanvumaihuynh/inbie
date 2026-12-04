public protocol MailStore: Sendable {
    func spaces() async throws -> [Space]
    func labels() async throws -> [MailLabel]
    func identities() async throws -> [Identity]
    func routeCandidates() async throws -> [RouteCandidate]
    func unreadCounts() async throws -> UnreadCounts
    func threads(matching query: ThreadQuery) async throws -> [ThreadSummary]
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
    func send(_ message: OutgoingMessage) async throws -> Message
    func reply(_ reply: Reply) async throws -> Message

    func changes() -> AsyncStream<Void>
}
