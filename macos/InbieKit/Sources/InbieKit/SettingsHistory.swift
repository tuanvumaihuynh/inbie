/// The Settings pages a person has been to, for Back and Forward.
public struct SettingsHistory: Sendable, Hashable {
    public private(set) var current: SettingsPage
    // The last page of each is the one next to the current page.
    private var earlier: [SettingsPage] = []
    private var later: [SettingsPage] = []

    public init(_ pane: SettingsPane) {
        current = .pane(pane)
    }

    public var canGoBack: Bool {
        !earlier.isEmpty
    }

    public var canGoForward: Bool {
        !later.isEmpty
    }

    public mutating func visit(_ page: SettingsPage) {
        guard page != current else {
            return
        }
        earlier.append(current)
        current = page
        later = []
    }

    public mutating func goBack() {
        guard let page = earlier.popLast() else {
            return
        }
        later.append(current)
        current = page
    }

    public mutating func goForward() {
        guard let page = later.popLast() else {
            return
        }
        earlier.append(current)
        current = page
    }

    /// Drops the pages of accounts that are gone. When one of them shows, the account list takes its place.
    public mutating func forgetAccounts(where isGone: (String) -> Bool) {
        forget { page in
            if case .account(let id) = page { isGone(id) } else { false }
        }
    }

    /// Drops the pages of Spaces that are gone. When one of them shows, the Space list takes its place.
    public mutating func forgetSpaces(where isGone: (String) -> Bool) {
        forget { page in
            if case .space(let id) = page { isGone(id) } else { false }
        }
    }

    private mutating func forget(where isGone: (SettingsPage) -> Bool) {
        // Dropping pages can leave the same page twice in a row, which would be a step that changes nothing.
        func pruned(_ pages: [SettingsPage]) -> [SettingsPage] {
            var kept: [SettingsPage] = []
            for page in pages.reversed() where !isGone(page) && page != (kept.last ?? current) {
                kept.append(page)
            }
            return kept.reversed()
        }

        if isGone(current) {
            current = .pane(current.pane)
        }
        earlier = pruned(earlier)
        later = pruned(later)
    }
}
