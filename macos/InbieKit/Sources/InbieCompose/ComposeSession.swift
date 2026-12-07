import Foundation
import InbieMail
import Observation

/// A message being written in its own window: a new message, a reply or a forward. It keeps itself
/// in Drafts a moment after the typing stops.
@MainActor
@Observable
public final class ComposeSession: Identifiable {
    public let id = UUID()
    public let kind: ComposeKind
    /// Nil for a new message, and for a draft whose answered message is gone.
    public let answer: ComposeAnswer?
    /// The From of a new message.
    public var fromAddress: String {
        didSet { edited(fromAddress != oldValue) }
    }
    /// The From of a reply or forward, locked to the address the mail came to; nil for a new message.
    public var fromLock: FromLock? {
        didSet { edited(fromLock != oldValue) }
    }
    public var toText: String {
        didSet { edited(toText != oldValue) }
    }
    public var ccText: String {
        didSet { edited(ccText != oldValue) }
    }
    public var subject: String {
        didSet { edited(subject != oldValue) }
    }
    public var body: String {
        didSet { edited(body != oldValue) }
    }
    public private(set) var attachments: [ComposeAttachment]
    /// The draft that holds the message once it was saved.
    public private(set) var draftID: Draft.ID?
    public private(set) var saveState = DraftSaveState.unchanged
    /// Why the last send or delete failed.
    public var problem: String?
    public private(set) var isSending = false
    /// Sent, discarded or closed: nothing more is saved.
    public private(set) var isFinished = false

    @ObservationIgnored private let store: any MailStore
    @ObservationIgnored private let autosaveDelay: Duration
    /// The save that waits for the typing to stop.
    @ObservationIgnored private(set) var autosave: Task<Void, Never>?
    @ObservationIgnored private var lastSave: Task<Void, Never>?
    /// The draft the last send handed to the outbox, which deleted it.
    @ObservationIgnored private var sentDraftID: Draft.ID?
    @ObservationIgnored private var revision = 0
    @ObservationIgnored private var savedRevision = 0

    public static let defaultAutosaveDelay = Duration.seconds(1.5)

    private init(
        store: any MailStore,
        kind: ComposeKind,
        answer: ComposeAnswer?,
        fromAddress: String,
        fromLock: FromLock?,
        to: [Address],
        cc: [Address] = [],
        subject: String,
        body: String = "",
        attachments: [ComposeAttachment] = [],
        draftID: Draft.ID? = nil,
        autosaveDelay: Duration
    ) {
        self.store = store
        self.kind = kind
        self.answer = answer
        self.fromAddress = fromAddress
        self.fromLock = fromLock
        toText = Address.typedList(to)
        ccText = Address.typedList(cc)
        self.subject = subject
        self.body = body
        self.attachments = attachments
        self.draftID = draftID
        saveState = draftID == nil ? .unchanged : .saved
        self.autosaveDelay = autosaveDelay
    }

    /// A new message from `address`.
    public convenience init(
        store: any MailStore,
        from address: String,
        to: [Address] = [],
        autosaveDelay: Duration = defaultAutosaveDelay
    ) {
        self.init(
            store: store, kind: .new, answer: nil, fromAddress: address, fromLock: nil, to: to, subject: "",
            autosaveDelay: autosaveDelay)
    }

    /// A reply, reply to all or forward of `message`, from the address it came to.
    public convenience init(
        store: any MailStore,
        answering message: Message,
        mode: Reply.Mode,
        identities: [Identity],
        autosaveDelay: Duration = defaultAutosaveDelay
    ) {
        let recipients = ReplyRecipients(message, identities: identities)
        let to: [Address] =
            switch mode {
            case .reply: recipients.reply
            case .replyAll: recipients.replyAll
            case .forward: []
            }
        let answer = ComposeAnswer(threadID: message.threadID, messageID: message.id, mode: mode)
        self.init(
            store: store,
            kind: answer.kind,
            answer: answer,
            fromAddress: "",
            fromLock: FromLock(receivingAddress: message.deliveredTo),
            to: to,
            subject: Self.subject(answering: message.subject, mode: mode),
            autosaveDelay: autosaveDelay
        )
    }

    /// A saved draft, opened again. `answered` is the message a reply or forward answers, when the
    /// store still has it.
    public convenience init(
        store: any MailStore,
        draft: Draft,
        answered: Message?,
        autosaveDelay: Duration = defaultAutosaveDelay
    ) {
        let answer = answered.flatMap { message in
            draft.kind == .new
                ? nil
                : ComposeAnswer(
                    threadID: message.threadID,
                    messageID: message.id,
                    mode: draft.kind == .forward ? .forward : .reply
                )
        }
        let lock = answer.map { _ in
            FromLock(receivingAddress: answered?.deliveredTo ?? draft.from, writtenFrom: draft.from)
        }
        self.init(
            store: store,
            kind: answer?.kind ?? .new,
            answer: answer,
            fromAddress: draft.from,
            fromLock: lock,
            to: draft.to,
            cc: draft.cc,
            subject: draft.subject,
            body: draft.body,
            attachments: draft.attachments.filter { !$0.isInline }.map { ComposeAttachment($0, ofDraft: draft.id) },
            draftID: draft.id,
            autosaveDelay: autosaveDelay
        )
    }

    // MARK: What it holds

    /// The address the message goes out from.
    public var from: String {
        fromLock?.address ?? fromAddress
    }

    public var title: String {
        subject.isEmpty ? "New Message" : subject
    }

    /// Nil unless every typed recipient looks like an address.
    public var recipients: [Address]? {
        Address.list(typed: toText)
    }

    /// Nil unless Cc is empty or every typed recipient looks like an address.
    public var ccRecipients: [Address]? {
        ccText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? [] : Address.list(typed: ccText)
    }

    public var attachmentBytes: Int {
        attachments.reduce(0) { $0 + $1.byteCount }
    }

    public var isOverAttachmentLimit: Bool {
        attachmentBytes > ComposeAttachment.limit
    }

    public var canSend: Bool {
        !isSending && !isFinished && !from.isEmpty && recipients != nil && ccRecipients != nil
            && !isOverAttachmentLimit
    }

    /// Nothing the person wrote: what an answer starts with does not count.
    public var isEmpty: Bool {
        let isBlank = { (text: String) in text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
        return isBlank(body) && attachments.isEmpty
            && (kind != .new || (isBlank(toText) && isBlank(ccText) && isBlank(subject)))
    }

    // MARK: Attachments

    /// Adds the files among `urls`; folders are skipped.
    public func attach(_ urls: [URL]) {
        add(urls.compactMap(ComposeAttachment.init(file:)))
    }

    public func add(_ added: [ComposeAttachment]) {
        guard !added.isEmpty else {
            return
        }
        attachments += added
        edited(true)
    }

    public func removeAttachment(_ id: ComposeAttachment.ID) {
        guard let index = attachments.firstIndex(where: { $0.id == id }) else {
            return
        }
        attachments.remove(at: index)
        edited(true)
    }

    // MARK: Saving

    /// Saves the draft now, after any save still running. Does nothing when nothing changed.
    public func save() async {
        autosave?.cancel()
        autosave = nil
        let previous = lastSave
        let current = Task { [weak self] in
            await previous?.value
            await self?.writeDraft()
        }
        lastSave = current
        await current.value
    }

    /// Hands the message to the outbox, which deletes its draft. Nil when it could not, with the
    /// reason in `problem`.
    public func send() async -> OutboxMessage? {
        guard canSend, let to = recipients, let cc = ccRecipients else {
            return nil
        }
        isSending = true
        defer {
            isSending = false
        }
        problem = nil
        autosave?.cancel()
        autosave = nil
        // A save still running may be making the draft the send deletes.
        await lastSave?.value
        let sources = attachments.map(\.source)
        do {
            let queued: OutboxMessage
            if let answer {
                queued = try await store.reply(
                    Reply(
                        threadID: answer.threadID,
                        messageID: answer.messageID,
                        mode: answer.mode,
                        fromOverride: fromLock?.fromOverride,
                        to: to,
                        cc: cc,
                        body: body,
                        attachments: sources,
                        draftID: draftID
                    )
                )
            } else {
                queued = try await store.send(
                    OutgoingMessage(
                        from: from,
                        to: to,
                        cc: cc,
                        subject: subject,
                        body: body,
                        attachments: sources,
                        draftID: draftID
                    )
                )
            }
            isFinished = true
            sentDraftID = draftID
            draftID = nil
            return queued
        } catch MailStoreError.noIdentity(let address) {
            problem =
                if fromLock == nil {
                    "No sending address matches \(address)."
                } else if address.isEmpty {
                    "The address this mail came to is unknown. Unlock From to choose one."
                } else {
                    "No sending address matches \(address). Unlock From to choose one."
                }
        } catch {
            problem = error.localizedDescription
        }
        return nil
    }

    /// The message came back from the outbox: it is written again, and saved to Drafts again.
    public func reopenAfterUndo() {
        isFinished = false
        // The outbox deleted the draft, and with it the files it held.
        let lost = attachments.filter { attachment in
            guard let sentDraftID, case .stored(let messageID, _, _) = attachment.source else {
                return false
            }
            return messageID == sentDraftID
        }
        attachments.removeAll { lost.contains($0) }
        edited(true)
        if !lost.isEmpty {
            problem = "Attach \(lost.map(\.name).formatted()) again: they left with the draft."
        }
    }

    /// What closing the window did with the message.
    public enum CloseOutcome: Sendable, Hashable {
        case nothing
        /// Nothing was written, so its draft, if any, was deleted.
        case discarded
        case keptInDrafts
        /// The core's words.
        case notSaved(String)
    }

    /// Keeps the message in Drafts, or deletes its draft when nothing was written.
    public func close() async -> CloseOutcome {
        // A send under way keeps the message; it is in the outbox, or back in the window it fails in.
        guard !isFinished, !isSending else {
            return .nothing
        }
        autosave?.cancel()
        autosave = nil
        guard !isEmpty else {
            isFinished = true
            await lastSave?.value
            if let draftID {
                try? await store.deleteDraft(id: draftID)
                self.draftID = nil
            }
            return .discarded
        }
        await save()
        isFinished = true
        if case .failed(let reason) = saveState {
            return .notSaved(reason)
        }
        return draftID == nil ? .nothing : .keptInDrafts
    }

    /// Deletes the draft. False, with the reason in `problem`, when the store could not.
    public func discard() async -> Bool {
        isFinished = true
        autosave?.cancel()
        autosave = nil
        await lastSave?.value
        guard let draftID else {
            return true
        }
        do {
            try await store.deleteDraft(id: draftID)
            self.draftID = nil
            return true
        } catch MailStoreError.draftNotFound {
            self.draftID = nil
            return true
        } catch {
            isFinished = false
            problem = error.localizedDescription
            return false
        }
    }

    private func edited(_ didChange: Bool) {
        guard didChange, !isFinished else {
            return
        }
        revision += 1
        problem = nil
        saveState = .saving
        autosave?.cancel()
        autosave = Task { [weak self, autosaveDelay] in
            do {
                try await Task.sleep(for: autosaveDelay)
            } catch {
                return
            }
            await self?.save()
        }
    }

    private func writeDraft() async {
        guard !isFinished, revision != savedRevision else {
            return
        }
        let revision = revision
        // An empty new message is no draft yet.
        guard draftID != nil || !isEmpty else {
            savedRevision = revision
            saveState = .unchanged
            return
        }
        var content = draftContent
        do {
            let draft: Draft
            do {
                draft = try await store.saveDraft(content)
            } catch MailStoreError.draftNotFound {
                // Deleted elsewhere: the message starts a new draft.
                content.draftID = nil
                draft = try await store.saveDraft(content)
            }
            draftID = draft.id
            savedRevision = revision
            if self.revision == revision {
                saveState = .saved
            }
        } catch {
            saveState = .failed(error.localizedDescription)
        }
    }

    var draftContent: DraftContent {
        DraftContent(
            draftID: draftID,
            kind: kind,
            answeredMessageID: answer?.messageID,
            from: from,
            to: Address.completeList(typed: toText),
            cc: Address.completeList(typed: ccText),
            subject: subject,
            body: body,
            attachments: attachments.map(\.source)
        )
    }

    private static func subject(answering subject: String, mode: Reply.Mode) -> String {
        let prefix = mode == .forward ? "Fwd: " : "Re: "
        return subject.lowercased().hasPrefix(prefix.lowercased()) ? subject : prefix + subject
    }
}
