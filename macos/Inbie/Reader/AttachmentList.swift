import InbieMail
import InbieMailMock
import SwiftUI

/// The files a message carries, under a line that counts them. Parts its HTML shows inline are left
/// out.
struct AttachmentList: View {
    let model: MailModel
    let message: Message

    var body: some View {
        let files = Self.files(of: message)
        if !files.isEmpty {
            let all = files.map { (reference: reference(to: $0), name: $0.displayName) }
            VStack(alignment: .leading, spacing: 7) {
                HStack {
                    Text(Self.summary(of: files))
                        .font(.subheadline)
                        .monospacedDigit()
                        .foregroundStyle(.secondary)
                    Spacer()
                    if files.count > 1 {
                        Button("Save All…") {
                            model.saveAttachments(all)
                        }
                        .controlSize(.small)
                    }
                }
                LazyVGrid(
                    columns: [
                        GridItem(.adaptive(minimum: AttachmentCard.width, maximum: AttachmentCard.width), spacing: 8)
                    ],
                    alignment: .leading,
                    spacing: 8
                ) {
                    ForEach(files) { attachment in
                        AttachmentCard(
                            model: model,
                            attachment: attachment,
                            reference: reference(to: attachment),
                            all: all
                        )
                    }
                }
            }
        }
    }

    private func reference(to attachment: Attachment) -> AttachmentReference {
        AttachmentReference(messageID: message.id, attachmentID: attachment.id)
    }

    static func files(of message: Message) -> [Attachment] {
        guard case .html = message.body else {
            return message.attachments
        }
        return message.attachments.filter { !($0.isInline && $0.contentID != nil) }
    }

    /// "3 Attachments · 2.2 MB"; the size only when every file's is known.
    static func summary(of files: [Attachment]) -> String {
        let count = files.count == 1 ? "1 Attachment" : "\(files.count) Attachments"
        guard files.allSatisfy({ $0.byteCount > 0 }) else {
            return count
        }
        let total = Int64(files.reduce(0) { $0 + $1.byteCount })
        return "\(count) · \(total.formatted(.byteCount(style: .file)))"
    }
}

#Preview("Attachment cards") {
    let model = MailModel(store: MockMailStore())
    let message = Message(
        id: "invoice-po-1",
        threadID: "invoice-po",
        from: Address(name: "Maya Lin", email: "maya@customer.test"),
        to: [],
        deliveredTo: "john@example.com",
        subject: "Invoice #4812 and PO-2094",
        date: .now,
        isSeen: true,
        mailbox: .inbox,
        body: .html("<p>Attached.</p>"),
        attachments: [
            Attachment(id: "2", fileName: "Invoice-4812.pdf", byteCount: 253_952, mimeType: "application/pdf"),
            Attachment(
                id: "3", fileName: "portal-404.png", byteCount: 96_256, mimeType: "image/png",
                contentID: "portal-404@customer.test", isInline: true),
            Attachment(id: "4", fileName: "exports-2026-06.zip", byteCount: 19_084_288, mimeType: "application/zip"),
            Attachment(id: "5", fileName: "PO-2094 Northwind.xlsx", byteCount: 65_536),
            Attachment(id: "6", fileName: "IMG_2041.jpg", byteCount: 2_516_582),
        ]
    )
    AttachmentList(model: model, message: message)
        .padding()
        .frame(width: 700)
        .task {
            // The ZIP is not on the server yet, so its card shows why.
            _ = await model.attachmentFile(AttachmentReference(messageID: message.id, attachmentID: "4"))
        }
}
