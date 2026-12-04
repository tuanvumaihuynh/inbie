import SwiftUI

struct Reader: View {
    let model: MailModel

    var body: some View {
        if let thread = model.thread {
            let spaceID = thread.spaceID(among: model.spaces)
            ThreadReader(
                thread: thread,
                space: model.spaces.first { $0.id == spaceID },
                labels: model.labels,
                identities: model.identities
            )
            .id(thread.id)
        } else {
            ContentUnavailableView("No Message Selected", systemImage: "envelope")
        }
    }
}
