import InbieKit
import SwiftUI

extension SettingsPane {
    var symbol: String {
        switch self {
        case .core: "cpu"
        case .accounts: "at"
        case .spaces: "square.stack.3d.up"
        case .reading: "textformat"
        }
    }

    var color: Color {
        switch self {
        case .accounts: .blue
        case .spaces: .indigo
        case .core, .reading: .gray
        }
    }
}
