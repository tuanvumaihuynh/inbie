import SwiftUI

/// Mirrors what the menu bar shows: `Commands` do not observe `@Observable` models.
@MainActor
final class MenuState: ObservableObject {
    static let shared = MenuState()

    @Published private(set) var content = MenuContent()

    func update(_ content: MenuContent) {
        if self.content != content {
            self.content = content
        }
    }
}
