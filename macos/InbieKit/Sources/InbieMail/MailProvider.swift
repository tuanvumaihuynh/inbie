/// Who runs an account's servers, for its icon and for how to make an app password.
public enum MailProvider: Sendable, Hashable, CaseIterable {
    case gmail
    case iCloud
    case other

    public var name: String {
        switch self {
        case .gmail: "Gmail"
        case .iCloud: "iCloud"
        case .other: "IMAP"
        }
    }
}
