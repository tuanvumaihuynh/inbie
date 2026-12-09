import SwiftUI

extension Binding where Value: Hashable {
    /// A binding to the value of an optional, or nil while it has none.
    ///
    /// Unlike `Binding(_:)`, it never force unwraps: when the value turns nil, a view still on screen
    /// for one more update reads the last value instead of crashing the app, and its writes are dropped.
    init?(unwrapping base: Binding<Value?>) {
        guard let last = base.wrappedValue else {
            return nil
        }
        self = base[unwrappedOr: last]
    }
}

extension Optional where Wrapped: Hashable {
    fileprivate subscript(unwrappedOr last: Wrapped) -> Wrapped {
        get { self ?? last }
        set {
            if self != nil {
                self = newValue
            }
        }
    }
}
