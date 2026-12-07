/// A file a message carries, or a part its HTML shows inline, such as an image a `cid:` URL names.
public struct Attachment: Sendable, Hashable, Identifiable {
    /// Names the attachment within its message, such as the IMAP part number `2` or `1.2`.
    public var id: String
    /// Empty when the part names none.
    public var fileName: String
    /// About how many bytes the file has; 0 when unknown.
    public var byteCount: Int
    /// Lowercased, such as `application/pdf`; empty when unknown.
    public var mimeType: String
    /// The Content-ID without angle brackets, which a `cid:` URL names.
    public var contentID: String?
    /// The part shows inside the HTML rather than as a file.
    public var isInline: Bool

    public init(
        id: String,
        fileName: String,
        byteCount: Int,
        mimeType: String = "",
        contentID: String? = nil,
        isInline: Bool = false
    ) {
        self.id = id
        self.fileName = fileName
        self.byteCount = byteCount
        self.mimeType = mimeType
        self.contentID = contentID
        self.isInline = isInline
    }
}

/// Which attachment of a stored message to read.
public struct AttachmentReference: Sendable, Hashable {
    public enum Part: Sendable, Hashable {
        /// The attachment's `id`.
        case id(Attachment.ID)
        /// The Content-ID a `cid:` URL names, without angle brackets.
        case contentID(String)
    }

    public var messageID: Message.ID
    public var part: Part

    public init(messageID: Message.ID, part: Part) {
        self.messageID = messageID
        self.part = part
    }

    public init(messageID: Message.ID, attachmentID: Attachment.ID) {
        self.init(messageID: messageID, part: .id(attachmentID))
    }

    public init(messageID: Message.ID, contentID: String) {
        self.init(messageID: messageID, part: .contentID(contentID))
    }
}

/// How much of an attachment has arrived.
public struct AttachmentProgress: Sendable, Hashable {
    public var receivedBytes: Int64
    /// The exact size once the first answer came; 0 before it.
    public var totalBytes: Int64

    /// From 0 to 1; 0 while the size is unknown.
    public var fractionCompleted: Double {
        totalBytes > 0 ? min(Double(receivedBytes) / Double(totalBytes), 1) : 0
    }

    public init(receivedBytes: Int64, totalBytes: Int64) {
        self.receivedBytes = receivedBytes
        self.totalBytes = totalBytes
    }
}
