import InbieMail

extension AccountStatus {
    /// What Settings → Accounts says beside the address. The core's message, when there is one, goes
    /// below it.
    public var title: String {
        switch self {
        case .syncing: "Syncing…"
        case .ok: "Up to date"
        case .authFailed: "Authentication failed"
        case .connectionError: "Connection error"
        case .paused: "Paused"
        }
    }
}
