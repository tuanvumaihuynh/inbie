import Foundation

/// A file to send or keep in a draft.
public enum OutgoingAttachment: Sendable, Hashable {
    /// A file on disk, read when the store takes the message. A nil name takes the file's.
    case file(URL, name: String? = nil)
    /// An attachment of a stored message, such as one a draft carries. A nil name takes the attachment's.
    case stored(messageID: Message.ID, attachmentID: Attachment.ID, name: String? = nil)
}
