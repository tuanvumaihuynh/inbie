import Foundation
import InbieMail

/// A file a message being written carries: one added from disk, or one its draft already holds.
public struct ComposeAttachment: Sendable, Hashable, Identifiable {
    public let id: UUID
    public var name: String
    /// 0 when unknown.
    public var byteCount: Int
    public var source: OutgoingAttachment

    public init(id: UUID = UUID(), name: String, byteCount: Int, source: OutgoingAttachment) {
        self.id = id
        self.name = name
        self.byteCount = byteCount
        self.source = source
    }

    /// A file on disk, or nil for a folder or a file that cannot be read.
    public init?(file url: URL) {
        let values = try? url.resourceValues(forKeys: [.isRegularFileKey, .fileSizeKey, .nameKey])
        guard values?.isRegularFile == true else {
            return nil
        }
        self.init(
            name: values?.name ?? url.lastPathComponent,
            byteCount: values?.fileSize ?? 0,
            source: .file(url)
        )
    }

    /// An attachment a saved draft holds, which the next save and the send keep.
    public init(_ attachment: Attachment, ofDraft draftID: Draft.ID) {
        self.init(
            name: attachment.fileName.isEmpty ? "Attachment" : attachment.fileName,
            byteCount: attachment.byteCount,
            source: .stored(messageID: draftID, attachmentID: attachment.id)
        )
    }

    /// The core's limit for the attachments of one message, in all.
    public static let limit = 25 << 20
}
