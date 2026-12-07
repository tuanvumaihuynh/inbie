import SwiftUI

/// Marks a `*@domain` route among addresses.
struct WildcardTag: View {
    var body: some View {
        Text("Wildcard")
            .font(.caption.weight(.medium))
            .foregroundStyle(.tint)
            .padding(.horizontal, 5)
            .padding(.vertical, 1)
            .background(.tint.quaternary, in: .rect(cornerRadius: 4))
    }
}
