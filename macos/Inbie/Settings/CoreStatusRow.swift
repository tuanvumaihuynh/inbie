import SwiftUI

/// The core and whether it answers, at the top of the Settings sidebar.
struct CoreStatusRow: View {
    let connection: CoreModel.Connection

    private static let iconSize: CGFloat = 32

    var body: some View {
        HStack(spacing: 8) {
            Image(nsImage: NSApp.applicationIconImage)
                .resizable()
                .frame(width: Self.iconSize, height: Self.iconSize)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 1) {
                Text("Inbie Core")
                Text(status)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 4)
        .accessibilityElement(children: .combine)
    }

    private var status: LocalizedStringKey {
        switch connection {
        case .connecting: "Connecting…"
        case .connected: "Running"
        case .notRunning: "Not Running"
        }
    }
}
