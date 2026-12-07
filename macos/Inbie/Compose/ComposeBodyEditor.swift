import AppKit
import SwiftUI

/// The text of the message, in a plain text view that takes dropped files as attachments rather than
/// as their paths.
struct ComposeBodyEditor: NSViewRepresentable {
    @Binding var text: String
    @Binding var isDropTargeted: Bool
    /// Takes the keyboard when the window opens.
    let isFocusedFirst: Bool
    let dropFiles: @MainActor ([URL]) -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(text: $text)
    }

    func makeNSView(context: Context) -> NSScrollView {
        let textView = FileDropTextView()
        textView.isRichText = false
        textView.importsGraphics = false
        textView.allowsUndo = true
        textView.drawsBackground = false
        textView.font = .systemFont(ofSize: NSFont.systemFontSize)
        textView.textColor = .labelColor
        textView.textContainerInset = NSSize(width: 11, height: 12)
        textView.isVerticallyResizable = true
        textView.isHorizontallyResizable = false
        textView.autoresizingMask = [.width]
        textView.maxSize = NSSize(width: CGFloat.greatestFiniteMagnitude, height: .greatestFiniteMagnitude)
        textView.textContainer?.widthTracksTextView = true
        textView.setAccessibilityLabel("Message")
        textView.string = text
        textView.delegate = context.coordinator
        textView.registerForDraggedTypes([.fileURL])
        textView.wantsFocusOnWindow = isFocusedFirst

        let scrollView = NSScrollView()
        scrollView.drawsBackground = false
        scrollView.hasVerticalScroller = true
        scrollView.autohidesScrollers = true
        scrollView.documentView = textView
        return scrollView
    }

    func updateNSView(_ scrollView: NSScrollView, context: Context) {
        context.coordinator.text = $text
        guard let textView = scrollView.documentView as? FileDropTextView else {
            return
        }
        if textView.string != text {
            textView.string = text
        }
        textView.dropTargetChanged = { isTargeted in
            if isDropTargeted != isTargeted {
                isDropTargeted = isTargeted
            }
        }
        textView.dropFiles = dropFiles
    }

    @MainActor
    final class Coordinator: NSObject, NSTextViewDelegate {
        var text: Binding<String>

        init(text: Binding<String>) {
            self.text = text
        }

        func textDidChange(_ notification: Notification) {
            guard let textView = notification.object as? NSTextView else {
                return
            }
            text.wrappedValue = textView.string
        }
    }
}

/// A text view that hands dropped files to the window instead of typing their paths.
final class FileDropTextView: NSTextView {
    var dropFiles: (@MainActor ([URL]) -> Void)?
    var dropTargetChanged: (@MainActor (Bool) -> Void)?
    var wantsFocusOnWindow = false

    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        if wantsFocusOnWindow, let window {
            wantsFocusOnWindow = false
            window.makeFirstResponder(self)
        }
    }

    override func draggingEntered(_ sender: any NSDraggingInfo) -> NSDragOperation {
        guard Self.files(in: sender).isEmpty else {
            dropTargetChanged?(true)
            return .copy
        }
        return super.draggingEntered(sender)
    }

    override func draggingUpdated(_ sender: any NSDraggingInfo) -> NSDragOperation {
        Self.files(in: sender).isEmpty ? super.draggingUpdated(sender) : .copy
    }

    override func draggingExited(_ sender: (any NSDraggingInfo)?) {
        dropTargetChanged?(false)
        super.draggingExited(sender)
    }

    override func draggingEnded(_ sender: any NSDraggingInfo) {
        dropTargetChanged?(false)
        super.draggingEnded(sender)
    }

    override func performDragOperation(_ sender: any NSDraggingInfo) -> Bool {
        let files = Self.files(in: sender)
        guard !files.isEmpty else {
            return super.performDragOperation(sender)
        }
        dropTargetChanged?(false)
        dropFiles?(files)
        return true
    }

    private static func files(in info: any NSDraggingInfo) -> [URL] {
        let objects = info.draggingPasteboard.readObjects(
            forClasses: [NSURL.self],
            options: [.urlReadingFileURLsOnly: true]
        )
        return objects as? [URL] ?? []
    }
}
