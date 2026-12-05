import AppKit
import SwiftUI

extension View {
    /// Lets the window resize, with the title beside the toolbar's leading buttons. The window
    /// modifiers of a `Settings` scene give it neither.
    func sidebarWindow() -> some View {
        background(SidebarWindowStyler())
    }
}

private struct SidebarWindowStyler: NSViewRepresentable {
    func makeNSView(context: Context) -> NSView {
        StylingView()
    }

    func updateNSView(_ view: NSView, context: Context) {}

    private final class StylingView: NSView {
        private var observation: NSKeyValueObservation?

        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            // The scene styles its window after this, and again as it reopens, so one change is not enough.
            observation = window?.observe(\.styleMask, options: [.initial]) { window, _ in
                // Not from inside the change being reported.
                Task { @MainActor in
                    window.styleMask.insert(.resizable)
                    window.toolbarStyle = .unified
                }
            }
        }
    }
}
