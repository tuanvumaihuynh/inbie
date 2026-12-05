import InbieMail
import SwiftUI

struct SpacePill: View {
    let space: Space

    var body: some View {
        Label {
            Text(space.name)
        } icon: {
            Image(systemName: space.symbol)
                .foregroundStyle(space.color.tint)
        }
        .labelStyle(.titleAndIcon)
        .modifier(ChipStyle())
    }
}
