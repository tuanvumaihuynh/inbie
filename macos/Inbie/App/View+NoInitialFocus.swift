import AppKit
import SwiftUI

extension View {
    /// Opens the window with nothing focused: no focus ring and no cursor.
    func noInitialFocus() -> some View {
        background(InitialFocusClearer())
    }
}

private struct InitialFocusClearer: NSViewRepresentable {
    func makeNSView(context: Context) -> NSView {
        ClearingView()
    }

    func updateNSView(_ view: NSView, context: Context) {}

    private final class ClearingView: NSView {
        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            guard let window else {
                return
            }
            // The window picks its first responder as it comes up, which is after this.
            Task {
                window.makeFirstResponder(nil)
            }
        }
    }
}
