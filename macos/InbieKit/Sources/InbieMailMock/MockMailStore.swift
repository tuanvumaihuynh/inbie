import Foundation
import InbieMail

public actor MockMailStore: MailStore {
    public nonisolated let capabilities: MailStoreCapabilities = [.labels, .spaceMoves]

    var storedSpaces: [Space]
    private let storedLabels: [MailLabel]
    var storedIdentities: [Identity]
    var storedAccounts: [Account]
    var storedMailboxes: [Mailbox]
    /// The messages each label or folder holds.
    var folderMessages: [Mailbox.ID: Set<Message.ID>]
    var storedDrafts: [Draft.ID: Draft] = [:]
    /// The files that attachments added to drafts and sent mail came from, by `messageID/attachmentID`.
    var attachmentSources: [String: URL] = [:]
    var storedThreads: [MailThread.ID: MailThread]
    var storedTrustedSenders: [TrustedSender.ID: TrustedSender] = [:]
    private let now: Date
    private let createdAt = Date.now
    private let sendDelay: Duration
    let signInDelay: Duration
    private var pendingSends: [PendingSend] = []
    let changeBroadcaster = Broadcaster<Void>()
    private let outboxBroadcaster = Broadcaster<[OutboxMessage]>(replaying: [])
    let statusBroadcaster = Broadcaster<AccountStatusChange>()
    let attachmentsDirectory = FileManager.default.temporaryDirectory
        .appending(path: "InbieMock-\(UUID().uuidString)/Attachments", directoryHint: .isDirectory)

    var matcher: ThreadMatcher {
        ThreadMatcher(
            spaces: storedSpaces, labels: storedLabels, mailboxes: storedMailboxes, folderMessages: folderMessages)
    }

    /// A sent message waits `sendDelay` in the outbox. One to an address at a `.invalid` domain is
    /// then refused and stays there. Looking up servers and signing in each take `signInDelay`, as
    /// a real server does.
    public init(now: Date = .now, sendDelay: Duration = .zero, signInDelay: Duration = .zero) {
        self.now = now
        self.sendDelay = sendDelay
        self.signInDelay = signInDelay
        storedSpaces = MailFixtures.spaces
        storedLabels = MailFixtures.labels
        storedIdentities = MailFixtures.identities
        storedAccounts = MailFixtures.accounts
        storedMailboxes = MailFixtures.mailboxes
        let threads = MailFixtures.threads(now: now).map { thread in
            var thread = thread
            for index in thread.messages.indices {
                thread.messages[index].accountID = MailFixtures.accountID(
                    receivingAt: thread.messages[index].deliveredTo)
            }
            return thread
        }
        storedThreads = Dictionary(uniqueKeysWithValues: threads.map { ($0.id, $0) })
        folderMessages = MailFixtures.folderThreads.mapValues { threadIDs in
            Set(
                threads.filter { threadIDs.contains($0.id) }.flatMap(\.messages)
                    .filter { $0.mailbox != .sent && $0.mailbox != .drafts }.map(\.id))
        }
        for message in threads.flatMap(\.messages) where message.mailbox == .drafts {
            storedDrafts[message.id] = Draft(
                id: message.id,
                accountID: message.accountID ?? MailFixtures.gmailAccountID,
                from: message.from.email,
                to: message.to,
                cc: message.cc,
                subject: message.subject,
                body: message.body.plainText,
                attachments: message.attachments,
                savedAt: message.date
            )
        }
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

    public func receivedAddresses() -> [ReceivedAddress] {
        let received = storedThreads.values.flatMap(\.messages)
            .filter { $0.mailbox != .sent && $0.mailbox != .drafts && !$0.deliveredTo.isEmpty }
        let byAddress = Dictionary(grouping: received) { $0.deliveredTo.lowercased() }
        return byAddress.map { address, messages in
            ReceivedAddress(
                email: address,
                messageCount: messages.count,
                lastReceivedAt: messages.map(\.date).max(),
                spaceID: Space.receiving(address, among: storedSpaces)?.id
            )
        }
        .sorted { ($0.messageCount, $1.email) > ($1.messageCount, $0.email) }
    }

    public func mailboxes() -> [Mailbox] {
        let matcher = matcher
        let threads = storedThreads.values
        return storedMailboxes.map { mailbox in
            var mailbox = mailbox
            let scope = MailScope.mailboxID(mailbox.id)
            mailbox.totalCount = threads.count { !matcher.messages(of: $0, in: scope).isEmpty }
            mailbox.unreadCount = threads.count { matcher.hasUnread($0, in: scope) }
            return mailbox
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
        return markingTrustedSenders(in: thread)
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
        try relocate(ids, to: .archive) { $0.mailbox == .inbox }
    }

    public func delete(_ ids: [MailThread.ID]) throws -> MailboxMove {
        try relocate(ids, to: .trash) { $0.mailbox != .trash }
    }

    public func move(_ ids: [MailThread.ID], toMailbox mailboxID: Mailbox.ID) throws -> MailboxMove {
        guard let target = storedMailboxes.first(where: { $0.id == mailboxID }) else {
            throw MailStoreError.mailboxNotFound(mailboxID)
        }
        for id in ids where try thread(id: id).messages.last?.accountID != target.accountID {
            throw MailStoreError.rejected("Mail can only move to a mailbox of its own account.")
        }
        let isReceived: (Message) -> Bool = { $0.mailbox != .sent && $0.mailbox != .drafts }
        if let role = target.role {
            return try relocate(ids, to: role) { isReceived($0) && $0.mailbox != role }
        }
        guard isLabel(target) else {
            let move = try relocate(ids, to: .archive) {
                isReceived($0) && !self.folderMessages[target.id, default: []].contains($0.id)
            }
            folderMessages[target.id, default: []].formUnion(move.messages.map(\.messageID))
            return move
        }
        // On Gmail, moving to a label adds it and takes the messages out of the inbox.
        var moved: [MailboxMove.MovedMessage] = []
        try updateThreads(ids) { thread in
            for index in thread.messages.indices
            where isReceived(thread.messages[index]) && thread.messages[index].mailbox != .trash {
                let message = thread.messages[index]
                guard !folderMessages[target.id, default: []].contains(message.id) else {
                    continue
                }
                moved.append(
                    MailboxMove.MovedMessage(
                        messageID: message.id,
                        role: message.mailbox,
                        mailboxID: message.mailbox == .inbox ? roleMailboxID(.inbox, of: message.accountID) : nil,
                        labelID: target.id
                    )
                )
                folderMessages[target.id, default: []].insert(message.id)
                if message.mailbox == .inbox {
                    thread.messages[index].mailbox = .archive
                }
            }
        }
        return MailboxMove(messages: moved)
    }

    public func setJunk(_ isJunk: Bool, for ids: [MailThread.ID]) throws -> MailboxMove {
        if isJunk {
            return try relocate(ids, to: .junk) { ![.sent, .drafts, .junk, .trash].contains($0.mailbox) }
        }
        return try relocate(ids, to: .inbox) { $0.mailbox == .junk }
    }

    public func undo(_ move: MailboxMove) throws {
        var pending = Dictionary(move.messages.map { ($0.messageID, $0) }, uniquingKeysWith: { first, _ in first })
        var restored: [MailThread] = []
        for var thread in storedThreads.values where thread.messages.contains(where: { pending[$0.id] != nil }) {
            for index in thread.messages.indices {
                guard let moved = pending.removeValue(forKey: thread.messages[index].id) else {
                    continue
                }
                if let labelID = moved.labelID {
                    folderMessages[labelID]?.remove(moved.messageID)
                } else {
                    for folder in folderMessages.keys where !isLabel(id: folder) {
                        folderMessages[folder]?.remove(moved.messageID)
                    }
                }
                if let mailboxID = moved.mailboxID,
                    storedMailboxes.contains(where: { $0.id == mailboxID && $0.role == nil })
                {
                    folderMessages[mailboxID, default: []].insert(moved.messageID)
                }
                thread.messages[index].mailbox = moved.role ?? .archive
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
            routes: space.routes,
            parentID: space.parentID
        )
        try requireNesting(of: created)
        storedSpaces.append(created)
        changeBroadcaster.send(())
        return created
    }

    public func updateSpace(_ space: Space) throws -> Space {
        guard let index = storedSpaces.firstIndex(where: { $0.id == space.id }) else {
            throw MailStoreError.spaceNotFound(space.id)
        }
        let name = space.name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !name.isEmpty else {
            throw MailStoreError.emptySpaceName
        }
        for route in space.routes {
            let pattern = route.pattern.lowercased()
            if let owner = storedSpaces.first(where: { other in
                other.id != space.id && other.routes.contains { $0.pattern.lowercased() == pattern }
            }) {
                throw MailStoreError.routeTaken(pattern: route.pattern, spaceName: owner.name)
            }
        }
        var updated = space
        updated.name = name
        try requireNesting(of: updated)
        storedSpaces[index] = updated
        changeBroadcaster.send(())
        return updated
    }

    public func deleteSpace(id: Space.ID, deletingInner: Bool) throws {
        guard storedSpaces.contains(where: { $0.id == id }) else {
            throw MailStoreError.spaceNotFound(id)
        }
        let inner = Set(Space.inner(of: id, among: storedSpaces).map(\.id))
        let deleted = deletingInner ? inner.union([id]) : [id]
        storedSpaces.removeAll { deleted.contains($0.id) }
        for index in storedSpaces.indices where inner.contains(storedSpaces[index].id) {
            storedSpaces[index].parentID = nil
        }
        for var thread in storedThreads.values where thread.spaceOverride.map(deleted.contains) ?? false {
            thread.spaceOverride = nil
            storedThreads[thread.id] = thread
        }
        changeBroadcaster.send(())
    }

    /// Refuses what the core refuses: a Space inside one that is not top-level, or a Space that holds
    /// Spaces going inside another.
    private func requireNesting(of space: Space) throws {
        guard let parentID = space.parentID else {
            return
        }
        guard parentID != space.id, let parent = storedSpaces.first(where: { $0.id == parentID }) else {
            throw MailStoreError.rejected("There is no Space for “\(space.name)” to be inside.")
        }
        guard Space.inner(of: space.id, among: storedSpaces).isEmpty else {
            throw MailStoreError.rejected("“\(space.name)” holds Spaces, so it can’t be inside another Space.")
        }
        guard parent.parentID == nil else {
            throw MailStoreError.rejected(
                "“\(parent.name)” is inside another Space; a Space can be inside only a top-level Space.")
        }
    }

    public func send(_ message: OutgoingMessage) throws -> OutboxMessage {
        let id = UUID().uuidString
        let sent = try sentMessage(
            id: id,
            threadID: UUID().uuidString,
            from: message.from,
            to: message.to,
            cc: message.cc,
            subject: message.subject,
            body: message.body,
            attachments: try attachments(message.attachments, of: id)
        )
        let queued = hold(sent, answering: nil)
        if let draftID = message.draftID {
            try? deleteDraft(id: draftID)
        }
        return queued
    }

    public func reply(_ reply: Reply) throws -> OutboxMessage {
        let thread = try thread(id: reply.threadID)
        guard let original = thread.messages.first(where: { $0.id == reply.messageID }) else {
            throw MailStoreError.messageNotFound(reply.messageID)
        }
        let prefix = reply.mode == .forward ? "Fwd: " : "Re: "
        let id = UUID().uuidString
        // A forward carries the earlier message's files, but not the images its HTML shows.
        let forwarded =
            reply.mode == .forward
            ? original.attachments.filter { !$0.isInline }.map {
                OutgoingAttachment.stored(messageID: original.id, attachmentID: $0.id)
            } : []
        let sent = try sentMessage(
            id: id,
            threadID: thread.id,
            from: reply.fromOverride ?? original.deliveredTo,
            to: reply.to,
            cc: reply.cc,
            subject: original.subject.hasPrefix(prefix) ? original.subject : prefix + original.subject,
            body: reply.body,
            attachments: try attachments(forwarded + reply.attachments, of: id)
        )
        let queued = hold(sent, answering: reply.mode == .forward ? nil : original.id)
        if let draftID = reply.draftID {
            try? deleteDraft(id: draftID)
        }
        return queued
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

    /// Made-up mail never arrives.
    public nonisolated func arrivals() -> AsyncStream<[ArrivedMessage]> {
        AsyncStream { $0.finish() }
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
    var currentDate: Date {
        now.addingTimeInterval(Date.now.timeIntervalSince(createdAt))
    }

    private func sentMessage(
        id: Message.ID,
        threadID: MailThread.ID,
        from address: String,
        to: [Address],
        cc: [Address],
        subject: String,
        body: String,
        attachments: [Attachment]
    ) throws -> Message {
        let identity = try Identity.sending(as: address, among: storedIdentities)
        return Message(
            id: id,
            threadID: threadID,
            from: Address(name: identity.name, email: address),
            to: to,
            cc: cc,
            deliveredTo: address,
            subject: subject,
            date: currentDate,
            isSeen: true,
            mailbox: .sent,
            body: .plain(body),
            attachments: attachments,
            accountID: MailFixtures.accountID(receivingAt: address)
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

    func updateThreads(_ ids: [MailThread.ID], _ change: (inout MailThread) -> Void) throws {
        let found = try ids.map { try thread(id: $0) }
        for var thread in found {
            change(&thread)
            storedThreads[thread.id] = thread
        }
        changeBroadcaster.send(())
    }

    /// Moves the messages `moves` picks to `destination`, out of any folder of an IMAP account. Gmail
    /// labels stay.
    private func relocate(
        _ ids: [MailThread.ID],
        to destination: MailboxRole,
        where moves: (Message) -> Bool
    ) throws -> MailboxMove {
        var moved: [MailboxMove.MovedMessage] = []
        try updateThreads(ids) { thread in
            for index in thread.messages.indices where moves(thread.messages[index]) {
                let message = thread.messages[index]
                let folder = folderMessages.first { !isLabel(id: $0.key) && $0.value.contains(message.id) }?.key
                moved.append(
                    MailboxMove.MovedMessage(
                        messageID: message.id,
                        role: folder == nil ? message.mailbox : nil,
                        mailboxID: folder ?? roleMailboxID(message.mailbox, of: message.accountID)
                    )
                )
                if let folder {
                    folderMessages[folder]?.remove(message.id)
                }
                thread.messages[index].mailbox = destination
            }
        }
        return MailboxMove(messages: moved)
    }

    private func roleMailboxID(_ role: MailboxRole, of accountID: Account.ID?) -> Mailbox.ID? {
        storedMailboxes.first { $0.accountID == accountID && $0.role == role }?.id
    }

    private func isLabel(id: Mailbox.ID) -> Bool {
        storedMailboxes.first { $0.id == id }.map(isLabel) ?? false
    }

    /// A Gmail mailbox without a role is a label, which a message carries besides its other mailboxes.
    private func isLabel(_ mailbox: Mailbox) -> Bool {
        mailbox.role == nil && storedAccounts.first { $0.id == mailbox.accountID }?.provider == .gmail
    }
}
