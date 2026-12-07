import InbieCompose

extension DraftSaveState {
    /// What the compose window says under its title.
    var subtitle: String {
        switch self {
        case .unchanged:
            "Draft"
        case .saving:
            "Saving…"
        case .saved:
            "Saved to Drafts"
        case .failed:
            "Not saved"
        }
    }
}
