import Foundation

/// A pane of the Settings window.
public enum SettingsPane: String, Sendable, CaseIterable, Identifiable {
    case core
    case accounts
    case reading

    /// The panes listed under the core's status, with a gap between groups.
    public static let groups: [[SettingsPane]] = [[.accounts], [.reading]]

    public var id: Self { self }

    public var title: String {
        switch self {
        case .core: "Core"
        case .accounts: "Accounts"
        case .reading: "Reading"
        }
    }

    /// What search looks through: the title, and the labels of the pane's rows.
    private var searchTerms: [String] {
        let rows =
            switch self {
            case .core: ["Inbie Core", "Status", "Version", "Socket", "Config", "Config Problems"]
            case .accounts:
                ["Add Account", "Remove Account", "Status", "Incoming Mail", "Outgoing Mail", "User Name", "Password"]
            case .reading: ["Message font", "Size", "Fixed-width font", "Use fixed-width font for plain-text mail"]
            }
        return [title] + rows
    }

    /// Whether the pane stays listed for `search`. An empty search keeps every pane.
    public func matches(_ search: String) -> Bool {
        let search = search.trimmingCharacters(in: .whitespacesAndNewlines)
        return search.isEmpty || searchTerms.contains { $0.localizedStandardContains(search) }
    }
}
