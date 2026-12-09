import Foundation
import InbieMail
import Observation

/// The Space being set up in the New Space sheet.
@MainActor
@Observable
final class NewSpaceDraft: Identifiable {
    var name = "" {
        didSet { problem = nil }
    }
    var color = SpaceColor.teal
    var symbol = SpaceSymbol.star.rawValue
    /// The top-level Space the new one goes inside.
    var parentID: Space.ID?
    /// In the order they were added.
    private(set) var routes: [Route] = [] {
        didSet { problem = nil }
    }
    /// Why the store refused the Space, in its words.
    var problem: String?
    var isCreating = false

    init(parentID: Space.ID? = nil) {
        self.parentID = parentID
    }

    func add(_ route: Route) {
        if !contains(route.pattern) {
            routes.append(route)
        }
    }

    func remove(_ route: Route) {
        routes.removeAll { $0.pattern.caseInsensitiveCompare(route.pattern) == .orderedSame }
    }

    func contains(_ pattern: String) -> Bool {
        routes.contains { $0.pattern.caseInsensitiveCompare(pattern) == .orderedSame }
    }

    /// Whether the address is checked in the list of addresses mail came to.
    subscript(routes address: String) -> Bool {
        get { contains(address) }
        set {
            if newValue {
                add(Route(pattern: address.lowercased()))
            } else {
                remove(Route(pattern: address))
            }
        }
    }

    /// What Create Space hands to the store.
    var outgoing: NewSpace {
        NewSpace(
            name: name.trimmingCharacters(in: .whitespacesAndNewlines),
            color: color,
            symbol: symbol,
            routes: routes,
            parentID: parentID
        )
    }

    var canCreate: Bool {
        !isCreating && outgoing.isReady
    }
}
