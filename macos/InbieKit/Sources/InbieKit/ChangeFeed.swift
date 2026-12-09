/// Tells which of the core's events change what the app shows of the mail.
struct ChangeFeed {
    private var phases: [String: Inbie_V1_SyncProgress.Phase] = [:]

    mutating func isChange(_ event: CoreEvent) -> Bool {
        switch event {
        case .threadsChanged, .configLoaded:
            return true
        case .syncProgress(let progress):
            // Progress within a phase comes often, and the threads it changes have an event.
            return phases.updateValue(progress.phase, forKey: progress.accountID) != progress.phase
        case .disconnected:
            phases = [:]
            return false
        case .outboxChanged, .accountStatusChanged, .messagesArrived:
            // Arrived mail's threads also come in a threadsChanged.
            return false
        }
    }
}
