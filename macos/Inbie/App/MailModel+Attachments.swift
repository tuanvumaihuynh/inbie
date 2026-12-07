import AppKit
import InbieMail
import UniformTypeIdentifiers

extension MailModel {
    /// Reads the attachment's file, showing its progress on the card. Nil when it failed, which the
    /// card then says.
    func attachmentFile(_ reference: AttachmentReference) async -> URL? {
        attachmentLoads[reference] = .loading(0)
        do {
            let url = try await store.attachmentFile(reference) { [weak self] progress in
                let fraction = progress.fractionCompleted
                Task { @MainActor in
                    if case .loading = self?.attachmentLoads[reference] {
                        self?.attachmentLoads[reference] = .loading(fraction)
                    }
                }
            }
            attachmentLoads[reference] = nil
            return url
        } catch {
            Self.logger.error("read an attachment: \(error.localizedDescription, privacy: .public)")
            attachmentLoads[reference] = .failed(error.localizedDescription)
            return nil
        }
    }

    /// The file a `cid:` URL in a message's HTML names, for the reader's web view.
    func inlinePart(_ contentID: String, of messageID: Message.ID) async throws -> URL {
        try await store.attachmentFile(AttachmentReference(messageID: messageID, contentID: contentID))
    }

    func quickLook(_ reference: AttachmentReference) {
        Task {
            if let url = await attachmentFile(reference) {
                QuickLookPanel.shared.show(url)
            }
        }
    }

    /// Opens the file in the app the person picks for its type, or in `application`.
    func openAttachment(_ reference: AttachmentReference, withApplicationAt application: URL? = nil) {
        Task {
            guard let url = await attachmentFile(reference) else {
                return
            }
            if let application {
                do {
                    try await NSWorkspace.shared.open(
                        [url], withApplicationAt: application, configuration: NSWorkspace.OpenConfiguration())
                } catch {
                    showToast(error.localizedDescription)
                }
            } else {
                NSWorkspace.shared.open(url)
            }
        }
    }

    func saveToDownloads(_ reference: AttachmentReference, named name: String) {
        Task {
            guard let url = await attachmentFile(reference),
                let downloads = FileManager.default.urls(for: .downloadsDirectory, in: .userDomainMask).first
            else {
                return
            }
            if let saved = copy(url, named: name, into: downloads) {
                showToast("Saved “\(saved.lastPathComponent)” to Downloads")
            }
        }
    }

    func saveAttachment(_ reference: AttachmentReference, named name: String) {
        let panel = NSSavePanel()
        panel.nameFieldStringValue = name
        panel.directoryURL = FileManager.default.urls(for: .downloadsDirectory, in: .userDomainMask).first
        guard panel.runModal() == .OK, let destination = panel.url else {
            return
        }
        Task {
            guard let url = await attachmentFile(reference) else {
                return
            }
            do {
                if FileManager.default.fileExists(atPath: destination.path(percentEncoded: false)) {
                    try FileManager.default.removeItem(at: destination)
                }
                try FileManager.default.copyItem(at: url, to: destination)
                showToast("Saved “\(destination.lastPathComponent)”")
            } catch {
                showToast(error.localizedDescription)
            }
        }
    }

    /// Asks for a folder, then saves each attachment there, beside any file of the same name.
    func saveAttachments(_ attachments: [(reference: AttachmentReference, name: String)]) {
        let panel = NSOpenPanel()
        panel.canChooseFiles = false
        panel.canChooseDirectories = true
        panel.canCreateDirectories = true
        panel.prompt = "Save"
        panel.message = "Choose where to save the attachments."
        panel.directoryURL = FileManager.default.urls(for: .downloadsDirectory, in: .userDomainMask).first
        guard panel.runModal() == .OK, let folder = panel.url else {
            return
        }
        Task {
            var saved = 0
            for attachment in attachments {
                if let url = await attachmentFile(attachment.reference),
                    copy(url, named: attachment.name, into: folder) != nil
                {
                    saved += 1
                }
            }
            if saved > 0 {
                showToast(saved == 1 ? "Saved 1 attachment" : "Saved \(saved) attachments")
            }
        }
    }

    /// Drags the file out of the card, read only when the drop asks for it.
    func dragProvider(for reference: AttachmentReference, attachment: Attachment) -> NSItemProvider {
        let provider = NSItemProvider()
        provider.suggestedName = attachment.fileName
        let type = AttachmentKind(attachment).contentType
        let store = store
        provider.registerFileRepresentation(forTypeIdentifier: type.identifier, visibility: .all) { completion in
            Task {
                do {
                    completion(try await store.attachmentFile(reference), false, nil)
                } catch {
                    completion(nil, false, error)
                }
            }
            return nil
        }
        return provider
    }

    /// Copies the file into the folder under a name no file there has yet.
    private func copy(_ url: URL, named name: String, into folder: URL) -> URL? {
        let name = name.isEmpty ? url.lastPathComponent : name.replacing("/", with: "-")
        let base = (name as NSString).deletingPathExtension
        let pathExtension = (name as NSString).pathExtension
        var destination = folder.appending(path: name)
        var number = 2
        while FileManager.default.fileExists(atPath: destination.path(percentEncoded: false)) {
            let numbered = pathExtension.isEmpty ? "\(base) \(number)" : "\(base) \(number).\(pathExtension)"
            destination = folder.appending(path: numbered)
            number += 1
        }
        do {
            try FileManager.default.copyItem(at: url, to: destination)
            return destination
        } catch {
            showToast(error.localizedDescription)
            return nil
        }
    }
}
