import InbieKit
import InbieMail
import SwiftUI

/// The Spaces, each opening its page, under the button that makes one.
struct SpaceList: View {
    let spaces: [Space]
    let navigation: SettingsNavigation
    let startNewSpace: () -> Void

    var body: some View {
        Form {
            Section {
                SpaceSettingsHeader(
                    title: "Spaces",
                    description: "Route aliases and wildcards into dedicated inboxes.",
                    symbol: SettingsPane.spaces.symbol,
                    color: SettingsPane.spaces.color
                ) {
                    Button("New Space…", action: startNewSpace)
                }
            }
            Section("Configured Spaces") {
                if spaces.isEmpty {
                    Text("No Spaces")
                        .foregroundStyle(.secondary)
                }
                ForEach(spaces) { space in
                    Button {
                        navigation.openSpace(space.id)
                    } label: {
                        SpaceListRow(space: space)
                    }
                    .buttonStyle(.plain)
                }
            }
        }
        .formStyle(.grouped)
    }
}
