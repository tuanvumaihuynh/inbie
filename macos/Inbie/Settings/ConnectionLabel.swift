import SwiftUI

struct ConnectionLabel: View {
    let connection: CoreModel.Connection

    var body: some View {
        switch connection {
        case .connecting:
            label("Connecting", symbol: "circle.dotted", color: .secondary)
        case .connected:
            label("Connected", symbol: "checkmark.circle.fill", color: .green)
        case .notRunning:
            label("Not running", symbol: "xmark.circle.fill", color: .red)
        }
    }

    private func label(_ title: LocalizedStringKey, symbol: String, color: Color) -> some View {
        Label {
            Text(title)
        } icon: {
            Image(systemName: symbol)
                .foregroundStyle(color)
        }
    }
}
