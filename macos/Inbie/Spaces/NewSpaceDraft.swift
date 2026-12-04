import Foundation
import InbieMail
import Observation

/// The Space being set up in the sheet.
@MainActor
@Observable
final class NewSpaceDraft: Identifiable {
    var name = "" {
        didSet { problem = nil }
    }
    var color = SpaceColor.pink
    var symbol = SpaceSymbol.globe
    private var routedAddresses: Set<String> = [] {
        didSet { problem = nil }
    }
    var problem: String?
    var isCreating = false

    subscript(routes address: String) -> Bool {
        get { routedAddresses.contains(address) }
        set {
            if newValue {
                routedAddresses.insert(address)
            } else {
                routedAddresses.remove(address)
            }
        }
    }

    /// What Create Space hands to the store, or nil until there is a name.
    var outgoing: NewSpace? {
        let name = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !name.isEmpty else {
            return nil
        }
        return NewSpace(
            name: name,
            color: color,
            symbol: symbol.rawValue,
            routes: routedAddresses.sorted().map { Route(pattern: $0) }
        )
    }
}
