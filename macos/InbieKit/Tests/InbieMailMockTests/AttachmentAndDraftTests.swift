import Foundation
import InbieMail
import InbieMailMock
import Synchronization
import Testing

struct AttachmentAndDraftTests {
    @Test
    func readsAPDFAndAnInlineImage() async throws {
        let store = makeStore()
        let message = try #require(try await store.thread(id: "invoice-po").messages.first)
        let heard = Mutex(0)

        let pdf = try await store.attachmentFile(AttachmentReference(messageID: message.id, attachmentID: "2")) { _ in
            heard.withLock { $0 += 1 }
        }
        let image = try await store.attachmentFile(
            AttachmentReference(messageID: message.id, contentID: "portal-404@customer.test"))

        #expect(pdf.lastPathComponent == "Invoice-4812.pdf")
        #expect(try Data(contentsOf: pdf).starts(with: Data("%PDF".utf8)))
        #expect(image.lastPathComponent == "portal-404.png")
        #expect(heard.withLock { $0 } > 0)
        #expect(message.attachments.filter(\.isInline).map(\.contentID) == ["portal-404@customer.test"])
    }

    @Test
    func anAttachmentNotOnTheServerYetIsUnavailable() async throws {
        let store = makeStore()

        await #expect(throws: MailStoreError.self) {
            try await store.attachmentFile(AttachmentReference(messageID: "invoice-po-1", attachmentID: "4"))
        }
        await #expect(throws: MailStoreError.attachmentNotFound) {
            try await store.attachmentFile(AttachmentReference(messageID: "invoice-po-1", attachmentID: "9"))
        }
    }

    @Test
    func savesReadsAndDeletesADraft() async throws {
        let store = makeStore()

        let saved = try await store.saveDraft(
            DraftContent(
                from: "john@example.com", to: [Address(email: "jane@example.org")], subject: "Plans",
                body: "Saturday?"))
        let resaved = try await store.saveDraft(
            DraftContent(draftID: saved.id, from: "john@example.com", subject: "Plans", body: "Sunday?"))

        #expect(resaved.id == saved.id)
        #expect(try await store.draft(id: saved.id).body == "Sunday?")
        #expect(try await store.threadIDs(.mailbox(.drafts)).count == 3)

        try await store.deleteDraft(id: saved.id)

        await #expect(throws: MailStoreError.draftNotFound(saved.id)) {
            try await store.draft(id: saved.id)
        }
        #expect(try await store.threadIDs(.mailbox(.drafts)).count == 2)
    }

    @Test
    func keepsADraftsAttachmentIntoTheSend() async throws {
        let store = makeStore()
        let draft = try await store.saveDraft(
            DraftContent(
                from: "john@example.com", subject: "Invoice",
                attachments: [.stored(messageID: "invoice-po-1", attachmentID: "2")]))

        let sent = try await store.send(
            OutgoingMessage(
                from: "john@example.com", to: [Address(email: "ap@customer.test")], subject: "Invoice", body: "Here",
                attachments: draft.attachments.map { .stored(messageID: draft.id, attachmentID: $0.id) },
                draftID: draft.id))

        #expect(draft.attachments.map(\.fileName) == ["Invoice-4812.pdf"])
        let thread = try await store.sentThread(of: sent)
        #expect(thread.messages.last?.attachments.map(\.fileName) == ["Invoice-4812.pdf"])
        await #expect(throws: MailStoreError.draftNotFound(draft.id)) {
            try await store.draft(id: draft.id)
        }
    }

    @Test
    func refusesMoreThan25MB() async throws {
        await #expect(throws: MailStoreError.rejected("Attachments can be up to 25 MB in all.")) {
            try await makeStore().send(
                OutgoingMessage(
                    from: "john@example.com", to: [], subject: "", body: "",
                    attachments: [
                        .stored(messageID: "invoice-po-1", attachmentID: "4"),
                        .stored(messageID: "invoice-po-1", attachmentID: "4"),
                    ]))
        }
    }

    @Test
    func listsTheSeededDrafts() async throws {
        let draft = try await makeStore().draft(id: "draft-thanks-1")

        #expect(draft.from == "john@example.com")
        #expect(draft.accountID == "1")
    }
}
