import Foundation
import InbieMail

extension MockMailStore {
    private static let largestSend = 25 * 1024 * 1024

    /// Serves the file an attachment was added from, or made-up bytes of its type in four steps.
    /// The ZIP of the invoice thread is not on the server yet.
    public func attachmentFile(
        _ reference: AttachmentReference,
        progress: (@Sendable (AttachmentProgress) -> Void)?
    ) throws -> URL {
        let message = storedThreads.values.lazy.flatMap(\.messages).first { $0.id == reference.messageID }
        let attachment = message?.attachments.first { attachment in
            switch reference.part {
            case .id(let id): attachment.id == id
            case .contentID(let contentID): attachment.contentID == contentID
            }
        }
        guard let attachment else {
            throw MailStoreError.attachmentNotFound
        }
        let key = "\(reference.messageID)/\(attachment.id)"
        guard !MailFixtures.unavailableAttachments.contains(key) else {
            throw MailStoreError.attachmentUnavailable("The attachment isn’t on the server yet. Try again later.")
        }
        let folder = attachmentsDirectory.appending(path: key, directoryHint: .isDirectory)
        let name = attachment.fileName.isEmpty ? "Attachment" : attachment.fileName.replacing("/", with: "-")
        let file = folder.appending(path: name)
        if FileManager.default.fileExists(atPath: file.path(percentEncoded: false)) {
            return file
        }
        let data =
            try attachmentSources[key].map { try Data(contentsOf: $0) }
            ?? MockAttachmentData.data(named: name, mimeType: attachment.mimeType)
        let total = Int64(data.count)
        for step in 1...4 {
            progress?(AttachmentProgress(receivedBytes: total * Int64(step) / 4, totalBytes: total))
        }
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        try data.write(to: file, options: .atomic)
        return file
    }

    /// The attachments a message being written carries, as the core would store them. Throws
    /// `MailStoreError.rejected` over 25 MB in all.
    func attachments(_ outgoing: [OutgoingAttachment], of messageID: Message.ID) throws -> [Attachment] {
        var made: [Attachment] = []
        for item in outgoing {
            let id = String(made.count + 2)
            switch item {
            case .file(let url, let name):
                let fileName = name ?? url.lastPathComponent
                let size = (try? url.resourceValues(forKeys: [.fileSizeKey]).fileSize) ?? 0
                made.append(
                    Attachment(
                        id: id, fileName: fileName, byteCount: size,
                        mimeType: MockAttachmentData.mimeType(ofFileNamed: fileName)))
                attachmentSources["\(messageID)/\(id)"] = url
            case .stored(let sourceID, let attachmentID, let name):
                let source = storedThreads.values.lazy.flatMap(\.messages).first { $0.id == sourceID }
                guard var attachment = source?.attachments.first(where: { $0.id == attachmentID }) else {
                    throw MailStoreError.attachmentNotFound
                }
                attachment.id = id
                attachment.fileName = name ?? attachment.fileName
                attachment.isInline = false
                attachment.contentID = nil
                made.append(attachment)
                attachmentSources["\(messageID)/\(id)"] = attachmentSources["\(sourceID)/\(attachmentID)"]
            }
        }
        guard made.reduce(0, { $0 + $1.byteCount }) <= Self.largestSend else {
            throw MailStoreError.rejected("Attachments can be up to 25 MB in all.")
        }
        return made
    }
}
