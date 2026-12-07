import Foundation
import InbieCompose
import InbieMail
import InbieMailMock
import SwiftUI

@MainActor
private enum ComposePreview {
    static let store = MockMailStore()
    static let model = MailModel(store: store)

    static func form(_ session: ComposeSession) -> some View {
        NavigationStack {
            ComposeForm(model: model, session: session)
        }
        .frame(width: 640, height: 600)
        .task {
            await model.reload()
        }
    }

    static func file(_ name: String, bytes: Int) -> ComposeAttachment {
        ComposeAttachment(name: name, byteCount: bytes, source: .file(URL(filePath: "/tmp/\(name)")))
    }

    static let answered = Message(
        id: "preview-answered",
        threadID: "preview-thread",
        from: Address(name: "Maya Lin", email: "maya@customer.test"),
        to: [Address(email: "support@lumenapp.test")],
        deliveredTo: "support@lumenapp.test",
        subject: "Invoice #4812",
        date: .now,
        isSeen: true,
        mailbox: .inbox,
        body: .plain("Attached the corrected invoice.")
    )
}

#Preview("New message") {
    ComposePreview.form(ComposeSession(store: ComposePreview.store, from: "john@example.com"))
}

#Preview("Reply") {
    ComposePreview.form(
        ComposeSession(
            store: ComposePreview.store,
            answering: ComposePreview.answered,
            mode: .reply,
            identities: []
        )
    )
}

#Preview("Too large") {
    let session = ComposeSession(
        store: ComposePreview.store,
        from: "john.doe@northwind.test",
        to: [Address(name: "Maya Lin", email: "maya@customer.test")]
    )
    session.subject = "PO-2094 confirmed"
    session.body = "Hi Maya,\n\nConfirmed on our side. Signed PO and the updated W-9 are attached."
    session.add([
        ComposePreview.file("PO-2094 signed.pdf", bytes: 312 << 10),
        ComposePreview.file("W-9 Northwind.pdf", bytes: 188 << 10),
        ComposePreview.file("site-walkthrough.mov", bytes: 30_900 << 10),
    ])
    return ComposePreview.form(session)
}

#Preview("Draft saved") {
    let draft = Draft(
        id: "preview-draft",
        accountID: "preview",
        from: "john.doe@northwind.test",
        to: [Address(name: "Maya Lin", email: "maya@customer.test")],
        subject: "PO-2094 confirmed",
        body: "Hi Maya,\n\nConfirmed on our side. Signed PO and the updated W-9 are attached.",
        attachments: [
            Attachment(id: "2", fileName: "PO-2094 signed.pdf", byteCount: 312 << 10),
            Attachment(id: "3", fileName: "W-9 Northwind.pdf", byteCount: 188 << 10),
        ]
    )
    ComposePreview.form(ComposeSession(store: ComposePreview.store, draft: draft, answered: nil))
}
