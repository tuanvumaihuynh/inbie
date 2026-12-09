import Connect
import Foundation
import InbieMail
import UniformTypeIdentifiers

/// The mail of a running core. The core keeps no labels and moves no thread between Spaces yet.
public actor ConnectMailStore: MailStore {
    /// `~/Library/Caches/Inbie/Attachments`, where attachments read from the core are kept.
    public static var defaultAttachmentsDirectory: URL {
        URL.cachesDirectory.appending(path: "Inbie/Attachments", directoryHint: .isDirectory)
    }

    public nonisolated let capabilities: MailStoreCapabilities = []

    private nonisolated let client: CoreClient
    private nonisolated let attachmentsDirectory: URL
    /// What `undo` hands back to the core, by the ID of the move the app holds.
    private var moves: [MailboxMove.ID: Inbie_V1_Move] = [:]

    public init(client: CoreClient, attachmentsDirectory: URL = ConnectMailStore.defaultAttachmentsDirectory) {
        self.client = client
        self.attachmentsDirectory = attachmentsDirectory
        // Files from an earlier run may belong to messages whose IDs the core gave again.
        try? FileManager.default.removeItem(at: attachmentsDirectory)
    }

    // MARK: Accounts

    public func accounts() async throws -> [InbieMail.Account] {
        try await client.accounts().map(accountFromProto)
    }

    public func discoverServers(for email: String) async throws -> ServerDiscovery {
        do {
            let email = email.trimmingCharacters(in: .whitespacesAndNewlines)
            return serverDiscoveryFromProto(try await client.discoverServers(email: email))
        } catch let error as ConnectError {
            throw accountError(error)
        }
    }

    public func addAccount(_ account: NewAccount) async throws -> InbieMail.Account {
        do {
            return accountFromProto(try await client.addAccount(addAccountRequestToProto(account)))
        } catch let error as ConnectError {
            throw accountError(error)
        }
    }

    public func updatePassword(_ password: String, forAccount id: InbieMail.Account.ID) async throws
        -> InbieMail.Account
    {
        do {
            return accountFromProto(try await client.updateAccountPassword(id: id, password: password))
        } catch let error as ConnectError where error.code == .notFound {
            throw MailStoreError.accountNotFound(id)
        } catch let error as ConnectError {
            throw accountError(error)
        }
    }

    public func removeAccount(id: InbieMail.Account.ID) async throws {
        do {
            try await client.removeAccount(id: id)
        } catch let error as ConnectError where error.code == .notFound {
            throw MailStoreError.accountNotFound(id)
        }
    }

    public nonisolated func accountStatusChanges() -> AsyncStream<AccountStatusChange> {
        AsyncStream { continuation in
            let task = Task {
                for await event in client.events() {
                    if case .accountStatusChanged(let changed) = event {
                        continuation.yield(accountStatusChangeFromProto(changed))
                    }
                }
                continuation.finish()
            }
            continuation.onTermination = { _ in task.cancel() }
        }
    }

    // MARK: Reading

    public func spaces() async throws -> [Space] {
        try await client.config().config.spaces.map(spaceFromProto)
    }

    public func labels() -> [MailLabel] {
        []
    }

    public func identities() async throws -> [Identity] {
        async let accounts = client.accounts()
        async let spaces = spaces()
        return InbieKit.identities(accounts: try await accounts, spaces: try await spaces)
    }

    public func routeCandidates() async throws -> [RouteCandidate] {
        try await client.accounts().map(identityFromProto).map {
            RouteCandidate(address: $0.address, provider: $0.provider)
        }
    }

    public func receivedAddresses() async throws -> [ReceivedAddress] {
        try await client.receivedAddresses().map(receivedAddressFromProto)
    }

    public func mailboxes() async throws -> [Mailbox] {
        try await client.mailboxes().map(mailboxFromProto)
    }

    public func unreadCounts() async throws -> UnreadCounts {
        unreadCountsFromProto(try await client.unreadCounts())
    }

    public func threads(matching query: ThreadQuery, page: ThreadPage.Token?) async throws -> ThreadPage {
        guard let request = listThreadsRequestToProto(query, page: page) else {
            return ThreadPage(threads: [])
        }
        do {
            return threadPageFromProto(try await client.listThreads(request))
        } catch let error as ConnectError where error.code == .notFound {
            switch query.scope {
            case .space(let id):
                throw MailStoreError.spaceNotFound(id)
            case .mailboxID(let id):
                throw MailStoreError.mailboxNotFound(id)
            case .allInboxes, .flagged, .mailbox:
                throw error
            }
        }
    }

    public func thread(id: MailThread.ID) async throws -> MailThread {
        do {
            return mailThreadFromProto(try await client.thread(id: id), id: id)
        } catch let error as ConnectError where error.code == .notFound {
            throw MailStoreError.threadNotFound(id)
        }
    }

    public nonisolated func attachmentFile(
        _ reference: AttachmentReference,
        progress: (@Sendable (AttachmentProgress) -> Void)?
    ) async throws -> URL {
        // The core caches the part; each read gets its own folder, because a draft keeps its
        // message ID when its files change.
        let folder = attachmentsDirectory.appending(path: UUID().uuidString, directoryHint: .isDirectory)
        do {
            return try await download(reference, into: folder, progress: progress)
        } catch let error as ConnectError where error.code == .notFound {
            throw MailStoreError.attachmentNotFound
        } catch let error as ConnectError where error.code == .unavailable {
            throw MailStoreError.attachmentUnavailable(error.localizedDescription)
        }
    }

    // MARK: Writing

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

    public func move(_ ids: [MailThread.ID], toMailbox mailboxID: Mailbox.ID) async throws -> MailboxMove {
        do {
            return keep(try await client.move(threadIDs: ids, toMailbox: mailboxID))
        } catch let error as ConnectError where error.code == .invalidArgument {
            throw MailStoreError.rejected(error.localizedDescription)
        } catch let error as ConnectError where error.code == .notFound {
            // The core says which: the mailbox or a thread.
            throw MailStoreError.rejected(error.localizedDescription)
        }
    }

    public func setJunk(_ isJunk: Bool, for ids: [MailThread.ID]) async throws -> MailboxMove {
        keep(try await client.setJunk(isJunk, threadIDs: ids))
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
        try await putSpace(created)
        return spaceFromProto(created)
    }

    public func updateSpace(_ space: Space) async throws -> Space {
        guard try await client.config().config.spaces.contains(where: { $0.id == space.id }) else {
            throw MailStoreError.spaceNotFound(space.id)
        }
        let updated = spaceToProto(space)
        try await putSpace(updated)
        return spaceFromProto(updated)
    }

    public func deleteSpace(id: Space.ID, deletingInner: Bool) async throws {
        do {
            try await client.deleteSpace(id: id, deletingInner: deletingInner)
        } catch let error as ConnectError where error.code == .notFound {
            throw MailStoreError.spaceNotFound(id)
        } catch let error as ConnectError where error.code == .failedPrecondition || error.code == .aborted {
            throw MailStoreError.rejected(error.localizedDescription)
        }
    }

    public func send(_ message: OutgoingMessage) async throws -> OutboxMessage {
        let queued = try await sending(sendRequestToProto(message))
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
        let queued = try await sending(sendRequestToProto(reply, from: from))
        return outboxMessageFromProto(queued, from: from)
    }

    public func cancelSend(_ id: OutboxMessage.ID) async throws {
        do {
            try await client.cancelSend(id: id)
        } catch let error as ConnectError where error.code == .failedPrecondition || error.code == .notFound {
            throw MailStoreError.alreadySent
        }
    }

    public func saveDraft(_ content: DraftContent) async throws -> Draft {
        do {
            return draftFromProto(try await client.saveDraft(saveDraftRequestToProto(content)))
        } catch let error as ConnectError where error.code == .invalidArgument || error.code == .failedPrecondition {
            throw MailStoreError.rejected(error.localizedDescription)
        } catch let error as ConnectError where error.code == .notFound {
            // A new draft can't be missing: the answered message or a stored file is.
            guard let draftID = content.draftID else {
                throw MailStoreError.rejected(error.localizedDescription)
            }
            throw MailStoreError.draftNotFound(draftID)
        }
    }

    public func draft(id: Draft.ID) async throws -> Draft {
        do {
            return draftFromProto(try await client.draft(id: id))
        } catch let error as ConnectError where error.code == .notFound {
            throw MailStoreError.draftNotFound(id)
        }
    }

    public func deleteDraft(id: Draft.ID) async throws {
        do {
            try await client.deleteDraft(id: id)
        } catch let error as ConnectError where error.code == .notFound {
            throw MailStoreError.draftNotFound(id)
        }
    }

    public func allowRemoteContent(inMessage id: InbieMail.Message.ID) async throws {
        do {
            try await client.allowRemoteContent(messageID: id)
        } catch let error as ConnectError where error.code == .notFound {
            throw MailStoreError.messageNotFound(id)
        }
    }

    public func trustSender(_ sender: String) async throws -> TrustedSender {
        do {
            return trustedSenderFromProto(try await client.trustSender(sender))
        } catch let error as ConnectError where error.code == .invalidArgument {
            throw MailStoreError.rejected(error.localizedDescription)
        }
    }

    public func trustedSenders() async throws -> [TrustedSender] {
        try await client.trustedSenders().map(trustedSenderFromProto)
    }

    public func removeTrustedSender(_ sender: TrustedSender.ID) async throws {
        do {
            try await client.removeTrustedSender(sender)
        } catch let error as ConnectError where error.code == .notFound {
            return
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

    public nonisolated func arrivals() -> AsyncStream<[ArrivedMessage]> {
        AsyncStream { continuation in
            let task = Task {
                for await event in client.events() {
                    if case .messagesArrived(let messages) = event {
                        continuation.yield(messages.map(arrivedMessageFromProto))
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

    // MARK: Helpers

    private func keep(_ move: Inbie_V1_Move) -> MailboxMove {
        let kept = mailboxMoveFromProto(move)
        if !kept.isEmpty {
            moves[kept.id] = move
        }
        return kept
    }

    private func putSpace(_ space: Inbie_V1_Space) async throws {
        do {
            try await client.putSpace(space)
        } catch let error as ConnectError
            where [.invalidArgument, .failedPrecondition, .aborted].contains(error.code)
        {
            throw MailStoreError.rejected(error.localizedDescription)
        }
    }

    /// The core's words for attachments over 25 MB or a file it cannot read.
    private func sending(_ request: Inbie_V1_SendRequest) async throws -> Inbie_V1_OutboxMessage {
        do {
            return try await client.send(request)
        } catch let error as ConnectError where error.code == .invalidArgument || error.code == .failedPrecondition {
            throw MailStoreError.rejected(error.localizedDescription)
        }
    }

    /// A wrong password, no servers found, or a sign-in Inbie cannot do, in the core's words.
    private func accountError(_ error: ConnectError) -> any Error {
        switch error.code {
        case .invalidArgument:
            MailStoreError.loginRefused(error.localizedDescription)
        case .notFound:
            MailStoreError.serversNotFound(error.localizedDescription)
        case .failedPrecondition:
            MailStoreError.signInNotSupported(error.localizedDescription)
        default:
            error
        }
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

    /// Reads the attachment into a file of its own in `folder`. The file appears only once it is
    /// whole, so a file in the folder is always a finished one.
    private nonisolated func download(
        _ reference: AttachmentReference,
        into folder: URL,
        progress: (@Sendable (AttachmentProgress) -> Void)?
    ) async throws -> URL {
        let files = FileManager.default
        let partial = attachmentsDirectory.appending(path: ".partial-\(UUID().uuidString)")
        try files.createDirectory(at: attachmentsDirectory, withIntermediateDirectories: true)
        guard files.createFile(atPath: partial.path(percentEncoded: false), contents: nil) else {
            throw CocoaError(.fileWriteUnknown, userInfo: [NSURLErrorKey: partial])
        }
        defer { try? files.removeItem(at: partial) }

        let handle = try FileHandle(forWritingTo: partial)
        var attachment: Inbie_V1_Attachment?
        var received: Int64 = 0
        do {
            for try await response in client.attachment(attachmentRequestToProto(reference)) {
                if response.hasAttachment {
                    attachment = response.attachment
                }
                if !response.data.isEmpty {
                    try handle.write(contentsOf: response.data)
                    received += Int64(response.data.count)
                }
                progress?(AttachmentProgress(receivedBytes: received, totalBytes: attachment?.size ?? 0))
            }
            try handle.close()
        } catch {
            try? handle.close()
            throw error
        }
        // A cancelled read ends the stream early without an error.
        try Task.checkCancellation()
        guard let attachment else {
            throw MailStoreError.attachmentNotFound
        }
        guard received == attachment.size else {
            throw MailStoreError.attachmentUnavailable("The attachment did not arrive whole. Try again.")
        }

        try files.createDirectory(at: folder, withIntermediateDirectories: true)
        let file = folder.appending(path: Self.fileName(of: attachment))
        try files.moveItem(at: partial, to: file)
        return file
    }

    /// The attachment's own name, so Quick Look and Finder show it, or one from its type.
    static func fileName(of attachment: Inbie_V1_Attachment) -> String {
        let named = safeName(attachment.name)
        if !named.isEmpty {
            return named
        }
        guard let fileExtension = UTType(mimeType: attachment.mimeType)?.preferredFilenameExtension else {
            return "Attachment"
        }
        return "Attachment.\(fileExtension)"
    }

    /// A name that stays one path component, and not a hidden one.
    private static func safeName(_ name: String) -> String {
        let replaced = String(name.map { $0 == "/" || $0 == ":" || $0.isNewline ? "-" : $0 })
        return String(replaced.drop { $0 == "." || $0.isWhitespace })
    }
}
