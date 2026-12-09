import Foundation

public protocol MailStore: Sendable {
    var capabilities: MailStoreCapabilities { get }

    // MARK: Accounts

    func accounts() async throws -> [Account]
    /// Finds the servers of an address. Throws `MailStoreError.serversNotFound` when there are none,
    /// so the person types them in, and `.signInNotSupported` for a sign-in Inbie cannot do.
    func discoverServers(for email: String) async throws -> ServerDiscovery
    /// Logs in to both servers before it saves anything; with no servers it finds them first. Throws
    /// `MailStoreError.loginRefused` with the server's words for a wrong password, and what
    /// `discoverServers(for:)` throws.
    func addAccount(_ account: NewAccount) async throws -> Account
    /// Logs in with the new password, saves it only when the login works, and starts the sync again.
    /// Throws `MailStoreError.loginRefused` for a wrong password.
    func updatePassword(_ password: String, forAccount id: Account.ID) async throws -> Account
    /// Deletes the account, its mail, and its password.
    func removeAccount(id: Account.ID) async throws
    /// Each account's status first, then each change.
    func accountStatusChanges() -> AsyncStream<AccountStatusChange>

    // MARK: Reading

    func spaces() async throws -> [Space]
    func labels() async throws -> [MailLabel]
    /// The addresses mail can be sent from: each account's own, and each address a Space covers.
    func identities() async throws -> [Identity]
    func routeCandidates() async throws -> [RouteCandidate]
    /// The addresses mail was received at, the one with the most mail first. Sent mail does not
    /// count.
    func receivedAddresses() async throws -> [ReceivedAddress]
    /// Every account's mailboxes in sidebar order: by account, the ones with a role first, then the
    /// folders and labels by path. `MailboxNode.outline(of:)` nests them.
    func mailboxes() async throws -> [Mailbox]
    func unreadCounts() async throws -> UnreadCounts
    /// The first page when `page` is nil, then the page its token starts.
    func threads(matching query: ThreadQuery, page: ThreadPage.Token?) async throws -> ThreadPage
    func thread(id: MailThread.ID) async throws -> MailThread
    /// A file holding the attachment, which the app can open, Quick Look or copy. A file read before
    /// comes back at once. `progress` hears how much arrived. Throws
    /// `MailStoreError.attachmentNotFound` and `.attachmentUnavailable`.
    func attachmentFile(
        _ reference: AttachmentReference,
        progress: (@Sendable (AttachmentProgress) -> Void)?
    ) async throws -> URL

    // MARK: Writing

    /// Marking as seen covers the whole thread. Marking as unseen marks the latest received message.
    func setSeen(_ isSeen: Bool, for ids: [MailThread.ID]) async throws
    /// Flagging marks the latest received message. Unflagging covers the whole thread.
    func setFlagged(_ isFlagged: Bool, for ids: [MailThread.ID]) async throws
    func archive(_ ids: [MailThread.ID]) async throws -> MailboxMove
    func delete(_ ids: [MailThread.ID]) async throws -> MailboxMove
    /// Moves the messages the list shows to a mailbox of their account; mail you sent or drafted
    /// stays. On Gmail, moving to a label adds it and takes the messages out of the inbox.
    func move(_ ids: [MailThread.ID], toMailbox mailboxID: Mailbox.ID) async throws -> MailboxMove
    /// Moves the threads to Spam, or, with `isJunk` false, their mail in Spam back to the inbox.
    func setJunk(_ isJunk: Bool, for ids: [MailThread.ID]) async throws -> MailboxMove
    func undo(_ move: MailboxMove) async throws
    func move(_ ids: [MailThread.ID], toSpace spaceID: Space.ID?) async throws
    func updateLabels(
        of ids: [MailThread.ID],
        adding added: Set<MailLabel.ID>,
        removing removed: Set<MailLabel.ID>
    ) async throws
    func addSenderRule(labelID: MailLabel.ID, sender: String) async throws

    func createSpace(_ space: NewSpace) async throws -> Space
    /// Replaces the Space that has the ID. Throws `MailStoreError.rejected` with the core's words for
    /// a Space it refuses.
    func updateSpace(_ space: Space) async throws -> Space
    /// Mail in the Space stays in All Inboxes; nothing is deleted from the accounts. The Spaces inside
    /// it are deleted too with `deletingInner`, and otherwise move to the top level.
    func deleteSpace(id: Space.ID, deletingInner: Bool) async throws

    /// The message waits in the outbox until it leaves.
    func send(_ message: OutgoingMessage) async throws -> OutboxMessage
    func reply(_ reply: Reply) async throws -> OutboxMessage
    /// Takes a message out of the outbox. Throws `MailStoreError.alreadySent` once it is leaving.
    func cancelSend(_ id: OutboxMessage.ID) async throws
    /// Keeps the draft's latest version, replacing the earlier one. Cheap enough to call while the
    /// person types.
    func saveDraft(_ content: DraftContent) async throws -> Draft
    /// What can be edited of a draft. Throws `MailStoreError.draftNotFound`.
    func draft(id: Draft.ID) async throws -> Draft
    /// Deletes the draft here and on the server.
    func deleteDraft(id: Draft.ID) async throws

    // MARK: Remote content

    /// The message loads its remote images from now on, in Spam too.
    func allowRemoteContent(inMessage id: Message.ID) async throws
    /// Trusts an address, or a domain with its subdomains, so its mail loads remote images when only
    /// trusted senders do. Throws `MailStoreError.rejected` for something that is neither.
    func trustSender(_ sender: String) async throws -> TrustedSender
    /// The trusted addresses and domains, sorted.
    func trustedSenders() async throws -> [TrustedSender]
    /// Stops trusting an address or a domain; one that is not trusted is left as it is.
    func removeTrustedSender(_ sender: TrustedSender.ID) async throws

    /// Every message the outbox holds: first as it is now, then after each change.
    func outbox() -> AsyncStream<[OutboxMessage]>
    func changes() -> AsyncStream<Void>
    /// Unread inbox mail as it arrives, in batches.
    func arrivals() -> AsyncStream<[ArrivedMessage]>
}

extension MailStore {
    public func attachmentFile(_ reference: AttachmentReference) async throws -> URL {
        try await attachmentFile(reference, progress: nil)
    }
}
