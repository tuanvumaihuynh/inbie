import Testing

@testable import InbieKit

struct SettingsPaneTests {
    @Test(arguments: [
        ("", SettingsPane.allCases),
        ("   ", SettingsPane.allCases),
        ("acc", [.accounts]),
        ("READING", [.reading]),
        (" font ", [.reading]),
        ("socket", [.core]),
        ("inbie core", [.core]),
        ("status", [.core, .accounts]),
        ("outgoing", [.accounts]),
        ("wildcard", [.spaces]),
        ("new space", [.spaces]),
        ("signature", []),
    ])
    func searchFindsPanesByTitleAndRowLabels(search: String, expected: [SettingsPane]) {
        #expect(SettingsPane.allCases.filter { $0.matches(search) } == expected)
    }

    @Test
    func groupsListEveryPaneButTheCore() {
        #expect(SettingsPane.groups.flatMap(\.self) == [.accounts, .spaces, .reading])
    }
}
