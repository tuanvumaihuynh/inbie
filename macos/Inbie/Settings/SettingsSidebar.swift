import InbieKit
import SwiftUI

/// The core's status, then the panes in groups, filtered by the search field.
struct SettingsSidebar: View {
    let connection: CoreModel.Connection
    @Bindable var navigation: SettingsNavigation

    var body: some View {
        List(selection: $navigation.selectedPane) {
            if SettingsPane.core.matches(navigation.search) {
                Section {
                    CoreStatusRow(connection: connection)
                        .tag(SettingsPane.core)
                }
            }
            ForEach(matchingGroups, id: \.self) { panes in
                Section {
                    ForEach(panes) { pane in
                        SettingsPaneRow(pane: pane)
                            .tag(pane)
                    }
                }
            }
        }
        .overlay {
            if !SettingsPane.allCases.contains(where: { $0.matches(navigation.search) }) {
                Text("No Results")
                    .foregroundStyle(.secondary)
            }
        }
        .searchable(text: $navigation.search, placement: .sidebar, prompt: "Search Settings")
    }

    private var matchingGroups: [[SettingsPane]] {
        SettingsPane.groups
            .map { $0.filter { $0.matches(navigation.search) } }
            .filter { !$0.isEmpty }
    }
}
