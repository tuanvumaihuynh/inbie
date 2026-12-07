import Foundation
import InbieMail
import InbieMailMock
import Testing

@testable import InbieCompose

@MainActor
struct ComposeSessionTests {
    private let store = MockMailStore(now: Date(timeIntervalSinceReferenceDate: 820_000_000))

    private func newMessage(delay: Duration = .milliseconds(50)) -> ComposeSession {
        ComposeSession(store: store, from: "john@example.com", autosaveDelay: delay)
    }

    private func draftCount() async throws -> Int {
        try await store.threads(matching: ThreadQuery(scope: .mailbox(.drafts)), page: nil).threads.count
    }

    // MARK: Autosave

    @Test
    func savesOnceAfterTheTypingStops() async throws {
        let session = newMessage()
        let before = try await draftCount()

        session.subject = "Plans"
        session.body = "Sat"
        session.body = "Saturday?"

        #expect(session.saveState == .saving)
        #expect(session.draftID == nil)
        await session.autosave?.value

        let id = try #require(session.draftID)
        #expect(session.saveState == .saved)
        #expect(try await store.draft(id: id).body == "Saturday?")
        #expect(try await draftCount() == before + 1)
    }

    @Test
    func keepsTheDraftIDAcrossSaves() async throws {
        let session = newMessage()
        let before = try await draftCount()

        session.body = "First"
        await session.save()
        let first = try #require(session.draftID)
        session.body = "Second"
        await session.save()

        #expect(session.draftID == first)
        #expect(try await store.draft(id: first).body == "Second")
        #expect(try await draftCount() == before + 1)
    }

    @Test
    func aTypedLetterRestartsTheWait() async throws {
        let session = newMessage(delay: .seconds(60))

        session.body = "Hello"
        let first = try #require(session.autosave)
        session.body = "Hello there"

        #expect(first.isCancelled)
        #expect(session.draftID == nil)
    }

    @Test
    func startsANewDraftWhenItsDraftWasDeletedElsewhere() async throws {
        let session = newMessage()
        session.body = "First"
        await session.save()
        let first = try #require(session.draftID)
        try await store.deleteDraft(id: first)

        session.body = "Second"
        await session.save()

        let second = try #require(session.draftID)
        #expect(second != first)
        #expect(try await store.draft(id: second).body == "Second")
    }

    @Test
    func opensADraftAgainWithItsAttachments() async throws {
        let saved = try await store.saveDraft(
            DraftContent(
                from: "john@example.com",
                to: [Address(email: "ap@customer.test")],
                subject: "Invoice",
                body: "Attached.",
                attachments: [.stored(messageID: "invoice-po-1", attachmentID: "2")]
            )
        )

        let session = ComposeSession(store: store, draft: try await store.draft(id: saved.id), answered: nil)

        #expect(session.draftID == saved.id)
        #expect(session.saveState == .saved)
        #expect(session.toText == "ap@customer.test")
        #expect(session.attachments.map(\.name) == ["Invoice-4812.pdf"])
        #expect(
            session.attachments.map(\.source) == [
                .stored(messageID: saved.id, attachmentID: try #require(saved.attachments.first).id)
            ])
    }

    // MARK: Closing

    @Test
    func closingAnUntouchedMessageKeepsNothing() async throws {
        let session = newMessage()
        let before = try await draftCount()

        #expect(await session.close() == .discarded)
        #expect(try await draftCount() == before)
    }

    @Test
    func closingAMessageEmptiedAgainDeletesItsDraft() async throws {
        let session = newMessage()
        let before = try await draftCount()
        session.body = "Hi"
        await session.save()
        let id = try #require(session.draftID)

        session.body = ""

        #expect(await session.close() == .discarded)
        await #expect(throws: MailStoreError.draftNotFound(id)) {
            try await store.draft(id: id)
        }
        #expect(try await draftCount() == before)
    }

    @Test
    func closingSavesWhatTheWaitHadNotYet() async throws {
        let session = newMessage(delay: .seconds(60))
        session.subject = "Plans"

        #expect(await session.close() == .keptInDrafts)
        let id = try #require(session.draftID)
        #expect(try await store.draft(id: id).subject == "Plans")
        #expect(session.isFinished)
    }

    @Test
    func deleteDraftRemovesIt() async throws {
        let session = newMessage()
        session.body = "Hi"
        await session.save()
        let id = try #require(session.draftID)

        #expect(await session.discard())

        await #expect(throws: MailStoreError.draftNotFound(id)) {
            try await store.draft(id: id)
        }
    }

    // MARK: Attachments

    @Test
    func countsTheAttachmentsAgainstTheLimit() throws {
        let folder = FileManager.default.temporaryDirectory.appending(path: "ComposeTests-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        defer {
            try? FileManager.default.removeItem(at: folder)
        }
        let small = folder.appending(path: "notes.txt")
        try Data(repeating: 1, count: 1_000).write(to: small)
        let large = folder.appending(path: "walkthrough.mov")
        try Data(count: ComposeAttachment.limit).write(to: large)
        let session = newMessage()
        session.toText = "jane@example.org"

        session.attach([small, folder])
        #expect(session.attachments.map(\.name) == ["notes.txt"])
        #expect(session.attachmentBytes == 1_000)
        #expect(session.canSend)

        session.attach([large])
        #expect(session.attachmentBytes == ComposeAttachment.limit + 1_000)
        #expect(session.isOverAttachmentLimit)
        #expect(!session.canSend)

        session.removeAttachment(try #require(session.attachments.first).id)
        #expect(!session.isOverAttachmentLimit)
        #expect(session.canSend)
    }

    // MARK: Answers

    @Test
    func aReplyIsLockedToTheAddressTheMailCameTo() throws {
        let message = Message(
            id: "m1",
            threadID: "t1",
            from: Address(name: "Maya", email: "maya@customer.test"),
            to: [Address(email: "support@lumenapp.test"), Address(email: "lee@customer.test")],
            deliveredTo: "support@lumenapp.test",
            subject: "Invoice",
            date: .now,
            isSeen: true,
            mailbox: .inbox,
            body: .plain("Hi")
        )

        let reply = ComposeSession(
            store: store, answering: message, mode: .replyAll, identities: MockIdentities.all)

        #expect(reply.kind == .reply)
        #expect(reply.subject == "Re: Invoice")
        #expect(reply.from == "support@lumenapp.test")
        #expect(reply.fromLock?.fromOverride == nil)
        #expect(reply.toText == "Maya <maya@customer.test>, lee@customer.test")
        #expect(reply.isEmpty)

        reply.fromLock?.unlock()
        reply.fromLock?.chosenAddress = "john@example.com"
        #expect(reply.from == "john@example.com")
        #expect(reply.fromLock?.fromOverride == "john@example.com")

        reply.fromLock?.lock()
        #expect(reply.from == "support@lumenapp.test")
        #expect(reply.fromLock?.fromOverride == nil)
    }

    @Test
    func aDraftWrittenFromAnotherAddressOpensUnlocked() {
        let lock = FromLock(receivingAddress: "support@lumenapp.test", writtenFrom: "john@example.com")
        let same = FromLock(receivingAddress: "support@lumenapp.test", writtenFrom: "Support@LumenApp.test")

        #expect(lock.isUnlocked)
        #expect(lock.fromOverride == "john@example.com")
        #expect(!same.isUnlocked)
    }

    // MARK: Sending

    @Test
    func sendingHandsTheDraftIDToTheOutbox() async throws {
        let session = newMessage()
        session.toText = "jane@example.org"
        session.subject = "Plans"
        session.body = "Saturday?"
        await session.save()
        let id = try #require(session.draftID)

        let queued = try #require(await session.send())

        #expect(queued.subject == "Plans")
        #expect(session.isFinished)
        #expect(session.draftID == nil)
        await #expect(throws: MailStoreError.draftNotFound(id)) {
            try await store.draft(id: id)
        }
        #expect(await session.close() == .nothing)
    }

    @Test
    func sendingWaitsForTheSaveThatMakesTheDraft() async throws {
        let session = newMessage(delay: .seconds(60))
        let before = try await draftCount()
        session.toText = "jane@example.org"
        session.body = "Saturday?"

        _ = try #require(await session.send())

        #expect(try await draftCount() == before)
    }

    @Test
    func aReplySendsThroughTheThread() async throws {
        let thread = try await store.thread(id: try #require(try await firstInboxThreadID()))
        let message = try #require(thread.messages.last { $0.mailbox == .inbox })
        let session = ComposeSession(store: store, answering: message, mode: .reply, identities: MockIdentities.all)
        session.body = "Thanks"
        await session.save()
        let id = try #require(session.draftID)
        #expect(try await store.draft(id: id).kind == .reply)
        #expect(try await store.draft(id: id).answeredMessageID == message.id)

        _ = try #require(await session.send())

        await #expect(throws: MailStoreError.draftNotFound(id)) {
            try await store.draft(id: id)
        }
    }

    @Test
    func aSendUndoneWritesTheMessageAgain() async throws {
        let session = newMessage()
        session.toText = "jane@example.org"
        session.body = "Saturday?"
        _ = try #require(await session.send())

        session.reopenAfterUndo()
        await session.save()

        #expect(!session.isFinished)
        #expect(session.draftID != nil)
    }

    private func firstInboxThreadID() async throws -> MailThread.ID? {
        try await store.threads(matching: ThreadQuery(scope: .allInboxes), page: nil).threads.first?.id
    }
}

private enum MockIdentities {
    static let all = [
        Identity(address: "john@example.com", name: "John Doe", provider: "Gmail"),
        Identity(address: "support@lumenapp.test", name: "Lumen Support", provider: "Cloudflare"),
    ]
}
