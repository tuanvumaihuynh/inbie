import Foundation

public enum MailStoreError: Error, Sendable, Hashable, LocalizedError {
    case threadNotFound(MailThread.ID)
    case messageNotFound(Message.ID)
    case spaceNotFound(Space.ID)
    case labelNotFound(MailLabel.ID)
    case noIdentity(for: String)
    case emptySpaceName
    case routeTaken(pattern: String, spaceName: String)
    case alreadySent
    case notSupported
    case unnamableSpace
    case spaceExists(name: String)
    case moveNotFound

    public var errorDescription: String? {
        switch self {
        case .threadNotFound:
            "The conversation no longer exists."
        case .messageNotFound:
            "The message no longer exists."
        case .spaceNotFound:
            "The Space no longer exists."
        case .labelNotFound:
            "The label no longer exists."
        case .noIdentity(let address):
            "No identity for \(address)."
        case .emptySpaceName:
            "A Space needs a name."
        case .routeTaken(let pattern, let spaceName):
            "\(pattern) already belongs to \(spaceName)."
        case .alreadySent:
            "The message was already sent."
        case .notSupported:
            "Inbie can’t do this yet."
        case .unnamableSpace:
            "A Space name needs a letter from A to Z or a digit."
        case .spaceExists(let name):
            "A Space named \(name) already exists."
        case .moveNotFound:
            "This change can no longer be undone."
        }
    }
}
