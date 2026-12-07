import InbieMail
import SwiftUI

struct SpaceColorPicker: View {
    @Binding var selection: SpaceColor

    /// `config.toml` allows more colors than a Space is offered.
    private static let choices: [SpaceColor] = [.blue, .indigo, .teal, .green, .orange, .red, .pink, .gray]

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
