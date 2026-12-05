import InbieMail
import SwiftUI

struct SpaceColorPicker: View {
    @Binding var selection: SpaceColor

    var body: some View {
        HStack(spacing: 10) {
            ForEach(SpaceColor.allCases, id: \.self) { color in
                ColorSwatch(color: color, selection: $selection)
            }
        }
        // Room for the selection ring.
        .padding(.vertical, 4)
    }
}
