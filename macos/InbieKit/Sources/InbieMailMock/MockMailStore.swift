import Foundation
import InbieMail

public actor MockMailStore: MailStore {
    public nonisolated let capabilities: MailStoreCapabilities = [.labels, .spaceMoves]

    private var storedSpaces: [Space]
    private let storedLabels: [MailLabel]
    private let storedIdentities: [Identity]
    private var storedThreads: [MailThread.ID: MailThread]
    private let now: Date
    private let createdAt = Date.now
    private let sendDelay: Duration
    private var pendingSends: [PendingSend] = []
    private let changeBroadcaster = Broadcaster<Void>()
    private let outboxBroadcaster = Broadcaster<[OutboxMessage]>(replaying: [])

    private var matcher: ThreadMatcher {
        ThreadMatcher(spaces: storedSpaces, labels: storedLabels)
    }

    /// A sent message waits `sendDelay` in the outbox. One to an address at a `.invalid` domain is
    /// then refused and stays there.
    public init(now: Date = .now, sendDelay: Duration = .zero) {
        self.now = now
        self.sendDelay = sendDelay
        storedSpaces = MailFixtures.spaces
        storedLabels = MailFixtures.labels
        storedIdentities = MailFixtures.identities
        storedThreads = Dictionary(uniqueKeysWithValues: MailFixtures.threads(now: now).map { ($0.id, $0) })
    }

    public func spaces() -> [Space] {
        storedSpaces
    }

    public func labels() -> [MailLabel] {
        storedLabels.sorted { $0.order < $1.order }
    }

    public func identities() -> [Identity] {
        storedIdentities.map { identity in
            var identity = identity
            identity.spaceID = Space.receiving(identity.address, among: storedSpaces)?.id
            return identity
        }
    }

    public func routeCandidates() -> [RouteCandidate] {
        let own = storedIdentities.map { RouteCandidate(address: $0.address, provider: $0.provider) }
        let received = Set(storedThreads.values.flatMap(\.messages).map { $0.deliveredTo.lowercased() })
            .subtracting(own.map { $0.address.lowercased() })
        return own
            + received.sorted().map { address in
                let identity = try? Identity.sending(as: address, among: storedIdentities)
                return RouteCandidate(address: address, provider: identity?.provider)
            }
    }

    public func unreadCounts() -> UnreadCounts {
        let matcher = matcher
        func count(_ scope: MailScope) -> Int {
            storedThreads.values.count { matcher.hasUnread($0, in: scope) }
        }
        var counts = UnreadCounts(allInboxes: count(.allInboxes), flagged: count(.flagged))
        for space in storedSpaces {
            let unread = count(.space(space.id))
            if unread > 0 {
                counts.spaces[space.id] = unread
            }
        }
        for role in MailboxRole.allCases where role != .drafts {
            let unread = count(.mailbox(role))
            if unread > 0 {
                counts.mailboxes[role] = unread
            }
        }
        return counts
    }

    /// Everything comes in one page.
    public func threads(matching query: ThreadQuery, page: ThreadPage.Token?) -> ThreadPage {
        let matcher = matcher
        let threads = storedThreads.values
            .compactMap { matcher.summary(of: $0, matching: query) }
            .sorted { ($0.date, $0.id) > ($1.date, $1.id) }
        return ThreadPage(threads: threads)
    }

    public func thread(id: MailThread.ID) throws -> MailThread {
        guard let thread = storedThreads[id] else {
            throw MailStoreError.threadNotFound(id)
        }
        return thread
    }

    public func setSeen(_ isSeen: Bool, for ids: [MailThread.ID]) throws {
        try updateThreads(ids) { thread in
            if isSeen {
                for index in thread.messages.indices {
                    thread.messages[index].isSeen = true
                }
            } else if let index = latestReceivedIndex(in: thread) {
                thread.messages[index].isSeen = false
            }
        }
    }

    public func setFlagged(_ isFlagged: Bool, for ids: [MailThread.ID]) throws {
        try updateThreads(ids) { thread in
            if !isFlagged {
                for index in thread.messages.indices {
                    thread.messages[index].isFlagged = false
                }
            } else if let index = latestReceivedIndex(in: thread) {
                thread.messages[index].isFlagged = true
            }
        }
    }

    public func archive(_ ids: [MailThread.ID]) throws -> MailboxMove {
        try moveMessages(of: ids, to: .archive) { $0 == .inbox }
    }

    public func delete(_ ids: [MailThread.ID]) throws -> MailboxMove {
        try moveMessages(of: ids, to: .trash) { $0 != .trash }
    }

    public func undo(_ move: MailboxMove) throws {
        var pending = move.previousMailboxes
        var restored: [MailThread] = []
        for var thread in storedThreads.values where thread.messages.contains(where: { pending[$0.id] != nil }) {
            for index in thread.messages.indices {
                if let mailbox = pending.removeValue(forKey: thread.messages[index].id) {
                    thread.messages[index].mailbox = mailbox
                }
            }
            restored.append(thread)
        }
        if let missing = pending.keys.min() {
            throw MailStoreError.messageNotFound(missing)
        }
        for thread in restored {
            storedThreads[thread.id] = thread
        }
        changeBroadcaster.send(())
    }

    public func move(_ ids: [MailThread.ID], toSpace spaceID: Space.ID?) throws {
        if let spaceID, !storedSpaces.contains(where: { $0.id == spaceID }) {
            throw MailStoreError.spaceNotFound(spaceID)
        }
        try updateThreads(ids) { $0.spaceOverride = spaceID }
    }

    public func updateLabels(
        of ids: [MailThread.ID],
        adding added: Set<MailLabel.ID>,
        removing removed: Set<MailLabel.ID>
    ) throws {
        try requireLabels(added.union(removed))
        try updateThreads(ids) { thread in
            for index in thread.messages.indices {
                thread.messages[index].labelIDs.formUnion(added)
                thread.messages[index].labelIDs.subtract(removed)
            }
        }
    }

    public func addSenderRule(labelID: MailLabel.ID, sender: String) throws {
        try requireLabels([labelID])
        let sender = sender.lowercased()
        for var thread in storedThreads.values {
            for index in thread.messages.indices where thread.messages[index].from.email.lowercased() == sender {
                thread.messages[index].labelIDs.insert(labelID)
            }
            storedThreads[thread.id] = thread
        }
        changeBroadcaster.send(())
    }

    public func createSpace(_ space: NewSpace) throws -> Space {
        let name = space.name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !name.isEmpty else {
            throw MailStoreError.emptySpaceName
        }
        for route in space.routes {
            let pattern = route.pattern.lowercased()
            if let owner = storedSpaces.first(where: { $0.routes.contains { $0.pattern.lowercased() == pattern } }) {
                throw MailStoreError.routeTaken(pattern: route.pattern, spaceName: owner.name)
            }
        }
        let created = Space(
            id: UUID().uuidString,
            name: name,
            color: space.color,
            symbol: space.symbol,
            routes: space.routes
        )
        storedSpaces.append(created)
        changeBroadcaster.send(())
        return created
    }

    public func send(_ message: OutgoingMessage) throws -> OutboxMessage {
        let sent = try sentMessage(
            threadID: UUID().uuidString,
            from: message.from,
            to: message.to,
            subject: message.subject,
            body: message.body
        )
        return hold(sent, answering: nil)
    }

    public func reply(_ reply: Reply) throws -> OutboxMessage {
        let thread = try thread(id: reply.threadID)
        guard let original = thread.messages.first(where: { $0.id == reply.messageID }) else {
            throw MailStoreError.messageNotFound(reply.messageID)
        }
        let prefix = reply.mode == .forward ? "Fwd: " : "Re: "
        let sent = try sentMessage(
            threadID: thread.id,
            from: reply.fromOverride ?? original.deliveredTo,
            to: reply.to,
            subject: original.subject.hasPrefix(prefix) ? original.subject : prefix + original.subject,
            body: reply.body
        )
        return hold(sent, answering: reply.mode == .forward ? nil : original.id)
    }

    public func cancelSend(_ id: OutboxMessage.ID) throws {
        guard let index = pendingSends.firstIndex(where: { $0.queued.id == id }) else {
            throw MailStoreError.alreadySent
        }
        pendingSends.remove(at: index).task?.cancel()
        publishOutbox()
    }

    public nonisolated func outbox() -> AsyncStream<[OutboxMessage]> {
        outboxBroadcaster.stream()
    }

    public nonisolated func changes() -> AsyncStream<Void> {
        changeBroadcaster.stream()
    }

    private func hold(_ message: Message, answering answeredID: Message.ID?) -> OutboxMessage {
        let queued = OutboxMessage(
            id: message.id,
            from: message.from.email,
            subject: message.subject,
            sendsAt: Date.now.addingTimeInterval(sendDelay / .seconds(1))
        )
        pendingSends.append(PendingSend(queued: queued, message: message, answeredID: answeredID))
        guard sendDelay > .zero else {
            deliver(queued.id)
            return queued
        }
        publishOutbox()
        pendingSends[pendingSends.count - 1].task = Task { [weak self, sendDelay] in
            do {
                try await Task.sleep(for: sendDelay)
            } catch {
                return
            }
            await self?.deliver(queued.id)
        }
        return queued
    }

    private func deliver(_ id: OutboxMessage.ID) {
        guard let index = pendingSends.firstIndex(where: { $0.queued.id == id }) else {
            return
        }
        if let refused = pendingSends[index].message.to.first(where: { $0.email.lowercased().hasSuffix(".invalid") }) {
            pendingSends[index].queued.problem = "The server refused \(refused.email)."
            pendingSends[index].queued.isFailed = true
            publishOutbox()
            return
        }
        let pending = pendingSends.remove(at: index)
        var message = pending.message
        message.date = currentDate
        var thread = storedThreads[message.threadID] ?? MailThread(id: message.threadID, messages: [])
        if let answered = thread.messages.firstIndex(where: { $0.id == pending.answeredID }) {
            thread.messages[answered].isAnswered = true
        }
        thread.messages.append(message)
        storedThreads[thread.id] = thread
        publishOutbox()
        changeBroadcaster.send(())
    }

    private func publishOutbox() {
        outboxBroadcaster.send(pendingSends.map(\.queued))
    }

    // Counting from `now` keeps new mail newer than the fixtures when a test pins the date.
    private var currentDate: Date {
        now.addingTimeInterval(Date.now.timeIntervalSince(createdAt))
    }

    private func sentMessage(
        threadID: MailThread.ID,
        from address: String,
        to: [Address],
        subject: String,
        body: String
    ) throws -> Message {
        let identity = try Identity.sending(as: address, among: storedIdentities)
        return Message(
            id: UUID().uuidString,
            threadID: threadID,
            from: Address(name: identity.name, email: address),
            to: to,
            deliveredTo: address,
            subject: subject,
            date: currentDate,
            isSeen: true,
            mailbox: .sent,
            body: .plain(body)
        )
    }

    private func latestReceivedIndex(in thread: MailThread) -> Int? {
        thread.messages.lastIndex { $0.mailbox != .sent && $0.mailbox != .drafts }
            ?? thread.messages.indices.last
    }

    private func requireLabels(_ ids: Set<MailLabel.ID>) throws {
        if let unknown = ids.subtracting(storedLabels.map(\.id)).min() {
            throw MailStoreError.labelNotFound(unknown)
        }
    }

    private func updateThreads(_ ids: [MailThread.ID], _ change: (inout MailThread) -> Void) throws {
        let found = try ids.map { try thread(id: $0) }
        for var thread in found {
            change(&thread)
            storedThreads[thread.id] = thread
        }
        changeBroadcaster.send(())
    }

    private func moveMessages(
        of ids: [MailThread.ID],
        to destination: MailboxRole,
        where moves: (MailboxRole) -> Bool
    ) throws -> MailboxMove {
        var previous: [Message.ID: MailboxRole] = [:]
        try updateThreads(ids) { thread in
            for index in thread.messages.indices where moves(thread.messages[index].mailbox) {
                previous[thread.messages[index].id] = thread.messages[index].mailbox
                thread.messages[index].mailbox = destination
            }
        }
        return MailboxMove(previousMailboxes: previous)
    }
}
