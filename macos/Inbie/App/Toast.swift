import Foundation

struct Toast: Equatable, Identifiable {
    let id = UUID()
    var text: String
    var canUndo: Bool
}
