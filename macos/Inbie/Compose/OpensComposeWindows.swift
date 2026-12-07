import SwiftUI

/// Lets the mail model open compose windows: for a reply, and for a send taken back.
struct OpensComposeWindows: ViewModifier {
    let model: MailModel
    @Environment(\.openWindow) private var openWindow

    func body(content: Content) -> some View {
        content.onAppear {
            model.openComposeWindow = openWindow
        }
    }
}
