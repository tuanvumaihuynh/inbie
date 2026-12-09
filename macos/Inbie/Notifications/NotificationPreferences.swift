import InbieMail
import SwiftUI

/// Which new mail shows a notification.
enum NewMailAlerts: String, CaseIterable, Identifiable {
    case allMail
    case spaces
    case off

    var id: Self { self }

    var title: String {
        switch self {
        case .allMail: "All New Mail"
        case .spaces: "Mail in Spaces"
        case .off: "Off"
        }
    }
}

/// What the Dock icon's badge counts.
enum DockBadge: String, CaseIterable, Identifiable {
    case unreadInAllInboxes
    case off

    var id: Self { self }

    var title: String {
        switch self {
        case .unreadInAllInboxes: "Unread in All Inboxes"
        case .off: "Off"
        }
    }
}

/// IDs of Spaces, kept in one defaults string, one per line.
struct SpaceIDSet: RawRepresentable, Equatable {
    var ids: Set<Space.ID>

    init(_ ids: Set<Space.ID> = []) {
        self.ids = ids
    }

    init(rawValue: String) {
        ids = Set(rawValue.split(separator: "\n").map(String.init))
    }

    var rawValue: String {
        ids.sorted().joined(separator: "\n")
    }
}

/// How Inbie tells you about new mail. The keys are read outside views too, by `MailNotifier`.
struct NotificationPreferences: DynamicProperty {
    static let alertsKey = "newMailAlerts"
    static let quietSpacesKey = "quietSpaceIDs"
    static let soundKey = "newMailSound"
    static let dockBadgeKey = "dockBadge"

    @AppStorage(alertsKey) var alerts = NewMailAlerts.allMail
    /// Spaces left out when only mail in Spaces notifies, so a new Space notifies.
    @AppStorage(quietSpacesKey) var quietSpaces = SpaceIDSet()
    @AppStorage(soundKey) var playsSound = true
    @AppStorage(dockBadgeKey) var dockBadge = DockBadge.unreadInAllInboxes

    /// Reads the preferences where no view does.
    static func stored(in defaults: UserDefaults = .standard) -> (alerts: NewMailAlerts, quietSpaces: Set<Space.ID>, playsSound: Bool) {
        (
            defaults.string(forKey: alertsKey).flatMap(NewMailAlerts.init) ?? .allMail,
            SpaceIDSet(rawValue: defaults.string(forKey: quietSpacesKey) ?? "").ids,
            defaults.object(forKey: soundKey) as? Bool ?? true
        )
    }

    /// Whether mail received in `space`, nil for none, shows a notification. A Space left out
    /// leaves out the Spaces inside it too.
    static func notifies(about space: Space?, alerts: NewMailAlerts, quietSpaces: Set<Space.ID>) -> Bool {
        switch alerts {
        case .allMail:
            true
        case .spaces:
            space.map { !quietSpaces.contains($0.id) && !quietSpaces.contains($0.parentID ?? "") } ?? false
        case .off:
            false
        }
    }
}
