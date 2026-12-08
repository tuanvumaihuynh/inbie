import InbieKit
import InbieMail
import SwiftUI

/// The Spaces, each opening its page, under the button that makes one. Spaces inside another follow it,
/// indented.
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
                ForEach(Space.nested(spaces), id: \.space.id) { outer, inner in
                    row(outer, innerCount: inner.count)
                    ForEach(inner) { space in
                        row(space, isInner: true)
                    }
                }
            }
        }
        .formStyle(.grouped)
    }

    private func row(_ space: Space, innerCount: Int = 0, isInner: Bool = false) -> some View {
        Button {
            navigation.openSpace(space.id)
        } label: {
            SpaceListRow(space: space, innerCount: innerCount, isInner: isInner)
        }
        .buttonStyle(.plain)
    }
}
