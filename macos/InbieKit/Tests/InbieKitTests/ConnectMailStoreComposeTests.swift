import Foundation
import InbieMail
import Synchronization
import Testing

@testable import InbieKit

private let mail = "/inbie.v1.MailService/"

@Suite(.timeLimit(.minutes(1)))
struct ConnectMailStoreComposeTests {
    @Test
    func sendsAttachmentsAndItsDraft() async throws {
        let answer = Inbie_V1_SendResponse.with { $0.message = .with { $0.id = "9" } }

        try await withMailStore([mail + "Send": try ok(answer)]) { server, store, _ in
            _ = try await store.send(
                OutgoingMessage(
                    from: "me@example.com", to: [Address(email: "jane@example.org")], subject: "Files", body: "Here",
                    attachments: [.file(URL(filePath: "/tmp/a.pdf")), .stored(messageID: "40", attachmentID: "2")],
                    draftID: "40"))

            let request: Inbie_V1_SendRequest = try sent(to: mail + "Send", of: server)
            #expect(request.attachments.map(\.path) == ["/tmp/a.pdf", ""])
            #expect(request.attachments.map(\.attachmentID) == ["", "2"])
            #expect(request.draftID == "40")
        }
    }

    @Test
    func tooLargeAttachmentsAreRefusedInTheCoresWords() async throws {
        let message = "the attachments are 31 MB, over the 25 MB limit"

        try await withMailStore([mail + "Send": failure("invalid_argument", message)]) { _, store, _ in
            let error = await #expect(throws: MailStoreError.rejected(message)) {
                try await store.send(
                    OutgoingMessage(
                        from: "me@example.com", to: [], subject: "", body: "",
                        attachments: [.file(URL(filePath: "/tmp/big.mov"))]))
            }
            #expect(error?.localizedDescription == message)
        }
    }

    @Test
    func savesReadsAndDeletesADraft() async throws {
        let draft = Inbie_V1_Draft.with {
            $0.id = "40"
            $0.accountID = "1"
            $0.kind = .new
            $0.from = "me@example.com"
            $0.subject = "Plans"
        }
        let routes = [
            mail + "SaveDraft": try ok(Inbie_V1_SaveDraftResponse.with { $0.draft = draft }),
            mail + "GetDraft": try ok(Inbie_V1_GetDraftResponse.with { $0.draft = draft }),
            mail + "DeleteDraft": try ok(Inbie_V1_DeleteDraftResponse()),
        ]

        try await withMailStore(routes) { server, store, _ in
            let saved = try await store.saveDraft(DraftContent(from: "me@example.com", subject: "Plans"))
            let read = try await store.draft(id: "40")
            try await store.deleteDraft(id: "40")

            #expect(saved.id == "40")
            #expect(read == saved)
            let save: Inbie_V1_SaveDraftRequest = try sent(to: mail + "SaveDraft", of: server)
            #expect(save.draftID.isEmpty)
            #expect(save.subject == "Plans")
            let get: Inbie_V1_GetDraftRequest = try sent(to: mail + "GetDraft", of: server)
            #expect(get.draftID == "40")
            let delete: Inbie_V1_DeleteDraftRequest = try sent(to: mail + "DeleteDraft", of: server)
            #expect(delete.draftID == "40")
        }
    }

    @Test
    func aMessageThatIsNoDraftIsMissing() async throws {
        try await withMailStore([mail + "GetDraft": failure("not_found", "not a draft")]) { _, store, _ in
            await #expect(throws: MailStoreError.draftNotFound("3")) {
                try await store.draft(id: "3")
            }
        }
    }

    @Test
    func readsAnAttachmentIntoAFreshFileEachTime() async throws {
        let bytes = Data("%PDF-1.4 a small file".utf8)
        let responses = [
            Inbie_V1_GetAttachmentResponse.with {
                $0.attachment = .with {
                    $0.id = "2"
                    $0.name = "Invoice.pdf"
                    $0.mimeType = "application/pdf"
                    $0.size = Int64(bytes.count)
                }
            },
            .with { $0.data = bytes.prefix(8) },
            .with { $0.data = bytes.dropFirst(8) },
        ]
        let seen = Seen()

        try await withMailStore([mail + "GetAttachment": try streamOf(responses)]) { server, store, folder in
            let file = try await store.attachmentFile(AttachmentReference(messageID: "3", attachmentID: "2")) {
                seen.append($0)
            }
            let again = try await store.attachmentFile(AttachmentReference(messageID: "3", attachmentID: "2"))

            #expect(file.lastPathComponent == "Invoice.pdf")
            #expect(file.path().hasPrefix(folder.path()))
            #expect(try Data(contentsOf: file) == bytes)
            #expect(again != file, "a draft keeps its message ID when its files change")
            #expect(try Data(contentsOf: again) == bytes)
            let request: Inbie_V1_GetAttachmentRequest = try streamed(to: mail + "GetAttachment", of: server)
            #expect(request.messageID == "3")
            #expect(request.part == .attachmentID("2"))
            #expect(
                seen.values.last
                    == AttachmentProgress(receivedBytes: Int64(bytes.count), totalBytes: Int64(bytes.count)))
            #expect(seen.values.map(\.receivedBytes) == [0, 8, Int64(bytes.count)])
        }
    }

    @Test
    func readsAnInlineImageByItsContentID() async throws {
        let responses = [
            Inbie_V1_GetAttachmentResponse.with {
                $0.attachment = .with {
                    $0.id = "1.2"
                    $0.mimeType = "image/png"
                    $0.size = 3
                    $0.contentID = "logo@example.org"
                }
                $0.data = Data([1, 2, 3])
            }
        ]

        try await withMailStore([mail + "GetAttachment": try streamOf(responses)]) { server, store, _ in
            let file = try await store.attachmentFile(
                AttachmentReference(messageID: "3", contentID: "logo@example.org"))

            #expect(file.lastPathComponent == "Attachment.png")
            #expect(try Data(contentsOf: file) == Data([1, 2, 3]))
            let request: Inbie_V1_GetAttachmentRequest = try streamed(to: mail + "GetAttachment", of: server)
            #expect(request.part == .contentID("logo@example.org"))
        }
    }

    @Test(arguments: [
        ("not_found", MailStoreError.attachmentNotFound),
        ("unavailable", .attachmentUnavailable("The message is not on the server yet")),
    ])
    func saysWhyAnAttachmentCannotBeRead(code: String, error: MailStoreError) async throws {
        let stream = try streamOf(
            [Inbie_V1_GetAttachmentResponse](), error: (code, "The message is not on the server yet"))

        try await withMailStore([mail + "GetAttachment": stream]) { _, store, folder in
            await #expect(throws: error) {
                try await store.attachmentFile(AttachmentReference(messageID: "3", attachmentID: "2"))
            }
            let kept = try FileManager.default.contentsOfDirectory(atPath: folder.path(percentEncoded: false))
            #expect(kept.isEmpty)
        }
    }

    @Test
    func keepsNoFileThatArrivedInPart() async throws {
        let responses = [
            Inbie_V1_GetAttachmentResponse.with {
                $0.attachment = .with {
                    $0.name = "a.pdf"
                    $0.size = 10
                }
                $0.data = Data([1, 2, 3])
            }
        ]

        try await withMailStore([mail + "GetAttachment": try streamOf(responses)]) { _, store, folder in
            await #expect(throws: MailStoreError.self) {
                try await store.attachmentFile(AttachmentReference(messageID: "3", attachmentID: "2"))
            }
            let kept = try FileManager.default.subpathsOfDirectory(atPath: folder.path(percentEncoded: false))
            #expect(!kept.contains { $0.hasSuffix("a.pdf") })
        }
    }

    @Test
    func theCoreKeepsNoLabelsOrSpaceMoves() async throws {
        try await withMailStore([:]) { _, store, _ in
            #expect(!store.capabilities.contains(.labels))
            #expect(!store.capabilities.contains(.spaceMoves))
        }
    }
}

/// Collects what a callback hears from another thread.
private final class Seen: Sendable {
    private let state = Mutex<[AttachmentProgress]>([])

    var values: [AttachmentProgress] {
        state.withLock { $0 }
    }

    func append(_ progress: AttachmentProgress) {
        state.withLock { $0.append(progress) }
    }
}
