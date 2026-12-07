/// How an account's sync goes.
public enum AccountStatus: Sendable, Hashable, CaseIterable {
    /// The sync connects or catches up with the server.
    case syncing
    /// The sync is up to date and waits for new mail.
    case ok
    /// The server refused the password. The sync waits for a new one.
    case authFailed
    /// The sync cannot reach or talk to the server, and tries again.
    case connectionError
    /// The sync stopped until the person changes a setting on the server.
    case paused

    /// Whether the account needs the person: Sign in again, or a setting on the server.
    public var needsAttention: Bool {
        self == .authFailed || self == .paused
    }
}

/// An account's new status, as the core announces it.
public struct AccountStatusChange: Sendable, Hashable {
    public var accountID: Account.ID
    public var status: AccountStatus
    /// Nil while the sync goes well.
    public var message: String?

    public init(accountID: Account.ID, status: AccountStatus, message: String? = nil) {
        self.accountID = accountID
        self.status = status
        self.message = message
    }
}
