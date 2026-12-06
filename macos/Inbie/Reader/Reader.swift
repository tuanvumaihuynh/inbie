import SwiftUI

struct Reader: View {
    let model: MailModel

    var body: some View {
        // The toolbar hangs on a view that stays while the content changes.
        ZStack {
            if let thread = model.thread {
                ThreadReader(
                    model: model,
                    thread: thread,
                    space: model.space(of: thread),
                    identities: model.identities
                )
                .id(thread.id)
            } else {
                ContentUnavailableView("No Message Selected", systemImage: "envelope")
            }
        }
        .toolbar {
            ReaderToolbar(model: model, spaces: model.spaces, target: model.selectedTarget)
        }
    }
}
