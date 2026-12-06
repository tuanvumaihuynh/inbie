extension Inbie_V1_Account {
    /// How far the account's sync has come, or its IMAP server while that is unknown.
    public func statusText(_ progress: Inbie_V1_SyncProgress?) -> String {
        guard let progress else {
            return imapHost
        }
        switch progress.phase {
        case .connecting:
            return "Connecting…"
        case .headers:
            return "Downloading headers: \(progress.done.formatted()) of \(progress.total.formatted())"
        case .bodies:
            return "Downloading messages: \(progress.done.formatted()) of \(progress.total.formatted())"
        case .idle:
            return "Up to date"
        case .paused:
            return progress.error.isEmpty ? "Paused" : "Paused: \(progress.error)"
        case .unspecified, .UNRECOGNIZED:
            return imapHost
        }
    }
}
