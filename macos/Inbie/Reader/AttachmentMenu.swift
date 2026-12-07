import AppKit
import InbieMail
import SwiftUI

/// Apple Mail's menu on an attachment.
struct AttachmentMenu: View {
    let model: MailModel
    let attachment: Attachment
    let kind: AttachmentKind
    let reference: AttachmentReference
    let all: [(reference: AttachmentReference, name: String)]

    var body: some View {
        Button("Quick Look “\(attachment.displayName)”") {
            model.quickLook(reference)
        }
        .keyboardShortcut(.space, modifiers: [])
        Divider()
        Button("Open") {
            model.openAttachment(reference)
        }
        let applications = NSWorkspace.shared.urlsForApplications(toOpen: kind.contentType)
        if !applications.isEmpty {
            Menu("Open With") {
                ForEach(applications, id: \.self) { application in
                    Button(FileManager.default.displayName(atPath: application.path(percentEncoded: false))) {
                        model.openAttachment(reference, withApplicationAt: application)
                    }
                }
            }
        }
        Divider()
        Button("Save to Downloads") {
            model.saveToDownloads(reference, named: attachment.fileName)
        }
        Button("Save Attachment…") {
            model.saveAttachment(reference, named: attachment.displayName)
        }
        if all.count > 1 {
            Button("Save All Attachments…") {
                model.saveAttachments(all)
            }
        }
    }
}
