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
    case accountNotFound(Account.ID)
    case mailboxNotFound(Mailbox.ID)
    case draftNotFound(Draft.ID)
    case attachmentNotFound
    /// The attachment cannot be read now, such as before it reached the server. The core's words.
    case attachmentUnavailable(String)
    /// No servers were found for the address; the person types them in. The core's words.
    case serversNotFound(String)
    /// The servers only take a sign-in Inbie cannot do, such as Sign in with Microsoft. The core's words.
    case signInNotSupported(String)
    /// A server refused the login, such as a wrong password. The core's words.
    case loginRefused(String)
    /// The core refused what it was given, such as attachments over 25 MB or a broken Space. The
    /// core's words.
    case rejected(String)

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
        case .accountNotFound:
            "The account no longer exists."
        case .mailboxNotFound:
            "The mailbox no longer exists."
        case .draftNotFound:
            "The draft no longer exists."
        case .attachmentNotFound:
            "The attachment no longer exists."
        case .attachmentUnavailable(let message), .serversNotFound(let message), .signInNotSupported(let message),
            .loginRefused(let message), .rejected(let message):
            message
        }
    }
}
