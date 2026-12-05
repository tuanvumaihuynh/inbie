import InbieMail
import SwiftUI

struct SpaceColorPicker: View {
    @Binding var selection: SpaceColor

    /// `config.toml` allows more colors than a new Space is offered.
    private static let choices: [SpaceColor] = [.blue, .purple, .orange, .green, .pink, .teal]

    var body: some View {
        HStack(spacing: 10) {
            ForEach(Self.choices, id: \.self) { color in
                ColorSwatch(color: color, selection: $selection)
            }
        }
        // Room for the selection ring.
        .padding(.vertical, 4)
    }
}
