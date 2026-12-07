import InbieCompose
import SwiftUI

/// The window a message is written in; several can be open at once.
struct ComposeWindow: View {
    static let sceneID = "compose"

    let model: MailModel
    let sessionID: ComposeSession.ID?
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openWindow) private var openWindow

    var body: some View {
        Group {
            if let session = sessionID.flatMap({ model.composeSessions[$0] }) {
                ComposeForm(model: model, session: session)
                    // Closing the window keeps the message in Drafts, or drops an empty one.
                    .onDisappear {
                        model.closeCompose(session)
                    }
            } else {
                // Sent, closed, or left from an earlier launch: there is no message to show.
                Color.clear
                    .frame(width: 1, height: 1)
                    .onAppear(perform: dismiss.callAsFunction)
            }
        }
        .onAppear {
            model.openComposeWindow = openWindow
        }
    }
}
