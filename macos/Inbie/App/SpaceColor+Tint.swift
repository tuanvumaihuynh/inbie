import InbieMail
import SwiftUI

extension SpaceColor {
    var tint: Color {
        switch self {
        case .blue: .blue
        case .purple: .purple
        case .orange: .orange
        case .green: .green
        case .pink: .pink
        case .teal: .teal
        case .red: .red
        case .yellow: .yellow
        case .indigo: .indigo
        case .gray: .gray
        }
    }
}
