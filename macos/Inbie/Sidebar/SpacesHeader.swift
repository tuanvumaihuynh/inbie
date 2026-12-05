import SwiftUI

struct SpacesHeader: View {
    let model: MailModel

    var body: some View {
        HStack {
            Text("Spaces")
            Spacer()
            Button("New Space", systemImage: "plus", action: model.openNewSpace)
                .labelStyle(.iconOnly)
                .buttonStyle(.borderless)
                .help("New Space")
        }
        .padding(.trailing, 8)
    }
}
