import InbieKit
import SwiftUI

struct SpaceList: View {
    let spaces: [Inbie_V1_Space]

    var body: some View {
        List {
            Section("Spaces") {
                ForEach(spaces, id: \.id) { space in
                    Label {
                        Text(space.id)
                    } icon: {
                        Image(systemName: space.symbolName)
                            .foregroundStyle(space.tint)
                    }
                }

                if spaces.isEmpty {
                    Text("No Spaces")
                        .foregroundStyle(.secondary)
                }
            }
        }
    }
}

extension Inbie_V1_Space {
    fileprivate var symbolName: String {
        NSImage(systemSymbolName: symbol, accessibilityDescription: nil) == nil ? "tray" : symbol
    }

    fileprivate var tint: Color {
        switch color {
        case "blue": .blue
        case "purple": .purple
        case "pink": .pink
        case "red": .red
        case "orange": .orange
        case "yellow": .yellow
        case "green": .green
        case "teal": .teal
        case "indigo": .indigo
        case "gray": .gray
        default: .secondary
        }
    }
}
