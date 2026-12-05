import InbieKit
import SwiftUI

extension SettingsPane {
    var symbol: String {
        switch self {
        case .core: "cpu"
        case .accounts: "at"
        case .reading: "textformat"
        }
    }

    var color: Color {
        switch self {
        case .accounts: .blue
        case .core, .reading: .gray
        }
    }
}
