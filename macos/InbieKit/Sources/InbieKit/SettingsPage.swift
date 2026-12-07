/// What the detail of the Settings window shows.
public enum SettingsPage: Sendable, Hashable {
    case pane(SettingsPane)
    case account(id: String)
    case space(id: String)

    /// The pane the page belongs to.
    public var pane: SettingsPane {
        switch self {
        case .pane(let pane): pane
        case .account: .accounts
        case .space: .spaces
        }
    }
}
