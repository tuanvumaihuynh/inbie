import InbieMail
import SwiftUI

struct SpaceMenuItems: View {
    @Bindable var model: MailModel
    let spaces: [Space]
    let target: ThreadTarget

    var body: some View {
        ForEach(spaces) { space in
            Toggle(isOn: $model[isThread: target.id, inSpace: space.id]) {
                Label(space.name, systemImage: space.symbol)
                    .labelStyle(.titleAndIcon)
            }
        }
        Divider()
        Toggle("No Space", isOn: $model[isThread: target.id, inSpace: nil])
            .disabled(!target.canRemoveFromSpace)
    }
}
