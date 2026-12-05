import SwiftUI

struct FontPopUpButton: NSViewRepresentable {
    let title: String
    let fonts: [ReadingFont]
    @Binding var selection: ReadingFont

    func makeCoordinator() -> Coordinator {
        Coordinator()
    }

    func makeNSView(context: Context) -> NSPopUpButton {
        let button = NSPopUpButton(frame: .zero, pullsDown: false)
        for font in fonts {
            let item = NSMenuItem(title: font.name, action: nil, keyEquivalent: "")
            if let menuFont = font.menuFont(size: NSFont.systemFontSize) {
                item.attributedTitle = NSAttributedString(string: font.name, attributes: [.font: menuFont])
            }
            button.menu?.addItem(item)
        }
        button.alignment = .right
        button.target = context.coordinator
        button.action = #selector(Coordinator.choose(_:))
        button.setAccessibilityLabel(title)
        return button
    }

    func updateNSView(_ button: NSPopUpButton, context: Context) {
        context.coordinator.selectionDidChange = { selection = fonts[$0] }
        if let index = fonts.firstIndex(of: selection) {
            button.selectItem(at: index)
        }
    }

    @MainActor
    final class Coordinator: NSObject {
        var selectionDidChange: (Int) -> Void = { _ in }

        @objc func choose(_ button: NSPopUpButton) {
            selectionDidChange(button.indexOfSelectedItem)
        }
    }
}
