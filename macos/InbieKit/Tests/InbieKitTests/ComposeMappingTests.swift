import Foundation
import InbieMail
import Testing

@testable import InbieKit

struct ComposeMappingTests {
    @Test
    func sendsFilesAndStoredAttachmentsWithItsDraft() {
        let message = OutgoingMessage(
            from: "me@example.com",
            to: [Address(email: "jane@example.org")],
            cc: [Address(name: "Ann", email: "ann@example.org")],
            bcc: [Address(email: "boss@example.org")],
            subject: "Files",
            body: "Here",
            attachments: [
                .file(URL(filePath: "/tmp/../tmp/report.pdf")),
                .file(URL(filePath: "/tmp/a.png"), name: "Chart.png"),
                .stored(messageID: "40", attachmentID: "2"),
            ],
            draftID: "40"
        )

        let request = sendRequestToProto(message)

        #expect(request.cc.map(\.email) == ["ann@example.org"])
        #expect(request.cc.map(\.name) == ["Ann"])
        #expect(request.bcc.map(\.email) == ["boss@example.org"])
        #expect(request.draftID == "40")
        #expect(
            request.attachments == [
                .with { $0.path = "/tmp/report.pdf" },
                .with {
                    $0.path = "/tmp/a.png"
                    $0.name = "Chart.png"
                },
                .with {
                    $0.messageID = "40"
                    $0.attachmentID = "2"
                },
            ])
    }

    @Test
    func aNewMessageWithoutADraftNamesNone() {
        let request = sendRequestToProto(OutgoingMessage(from: "me@example.com", to: [], subject: "", body: ""))

        #expect(request.draftID.isEmpty)
        #expect(request.attachments.isEmpty)
    }

    @Test
    func repliesWithFilesAndItsDraft() {
        let reply = Reply(
            threadID: "7", messageID: "3", mode: .replyAll, to: [Address(email: "jane@example.org")],
            cc: [Address(email: "ann@example.org")], body: "Yes",
            attachments: [.file(URL(filePath: "/tmp/a.pdf"))], draftID: "41")

        let request = sendRequestToProto(reply, from: "me@example.com")

        #expect(request.kind == .reply)
        #expect(request.cc.map(\.email) == ["ann@example.org"])
        #expect(request.attachments.map(\.path) == ["/tmp/a.pdf"])
        #expect(request.draftID == "41")
    }

    @Test
    func savesADraft() {
        let content = DraftContent(
            draftID: "40", kind: .forward, answeredMessageID: "3", from: "me@example.com",
            to: [Address(email: "jane@example.org")], subject: "Fwd: Plans", body: "See below",
            attachments: [.stored(messageID: "40", attachmentID: "2", name: "Plan.pdf")])

        let request = saveDraftRequestToProto(content)

        #expect(request.draftID == "40")
        #expect(request.kind == .forward)
        #expect(request.messageID == "3")
        #expect(request.from == "me@example.com")
        #expect(request.to.map(\.email) == ["jane@example.org"])
        #expect(request.subject == "Fwd: Plans")
        #expect(request.body == "See below")
        #expect(request.attachments.map(\.name) == ["Plan.pdf"])
    }

    @Test
    func aNewDraftHasNoID() {
        #expect(saveDraftRequestToProto(DraftContent(from: "me@example.com")).draftID.isEmpty)
    }

    @Test
    func readsADraft() {
        let saved = Date(timeIntervalSince1970: 1_800_000_000)

        let draft = draftFromProto(
            .with {
                $0.id = "40"
                $0.accountID = "1"
                $0.kind = .reply
                $0.messageID = "3"
                $0.from = "me@example.com"
                $0.to = [.with { $0.email = "jane@example.org" }]
                $0.bcc = [.with { $0.email = "boss@example.org" }]
                $0.subject = "Re: Plans"
                $0.body = "Sounds good"
                $0.attachments = [
                    .with {
                        $0.id = "2"
                        $0.name = "a.pdf"
                        $0.size = 10
                    }
                ]
                $0.savedAt = .init(date: saved)
            })

        #expect(
            draft
                == Draft(
                    id: "40", accountID: "1", kind: .reply, answeredMessageID: "3", from: "me@example.com",
                    to: [Address(email: "jane@example.org")], bcc: [Address(email: "boss@example.org")],
                    subject: "Re: Plans", body: "Sounds good",
                    attachments: [Attachment(id: "2", fileName: "a.pdf", byteCount: 10)], savedAt: saved))
    }

    @Test
    func aDraftAnotherAppWroteIsNew() {
        let draft = draftFromProto(.with { $0.id = "40" })

        #expect(draft.kind == .new)
        #expect(draft.answeredMessageID == nil)
        #expect(draft.savedAt == nil)
    }

    @Test
    func asksForAnAttachmentByIDOrContentID() {
        let byID = attachmentRequestToProto(AttachmentReference(messageID: "3", attachmentID: "1.2"))
        let byContentID = attachmentRequestToProto(AttachmentReference(messageID: "3", contentID: "logo@example.org"))

        #expect(byID.messageID == "3")
        #expect(byID.part == .attachmentID("1.2"))
        #expect(byContentID.part == .contentID("logo@example.org"))
    }

    @Test(arguments: [
        ("Invoice.pdf", "application/pdf", "Invoice.pdf"),
        ("../../etc/passwd", "text/plain", "-..-etc-passwd"),
        ("", "application/pdf", "Attachment.pdf"),
        ("", "application/x-unknown-thing", "Attachment"),
    ])
    func namesTheFileItWrites(name: String, mimeType: String, expected: String) {
        let attachment = Inbie_V1_Attachment.with {
            $0.name = name
            $0.mimeType = mimeType
        }

        #expect(ConnectMailStore.fileName(of: attachment) == expected)
    }
}
