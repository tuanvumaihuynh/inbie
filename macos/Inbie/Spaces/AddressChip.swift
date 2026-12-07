import InbieMail
import SwiftUI

/// A route chosen for the new Space, with the button that takes it out.
struct AddressChip: View {
    let route: Route
    let remove: () -> Void

    var body: some View {
        HStack(spacing: 5) {
            // Verbatim: a localized string would turn the address into a link.
            Text(verbatim: route.pattern)
                .fontDesign(.monospaced)
                .lineLimit(1)
                .truncationMode(.middle)
            if route.isWildcard {
                WildcardTag()
            }
            Button("Remove \(route.pattern)", systemImage: "xmark", action: remove)
                .labelStyle(.iconOnly)
                .buttonStyle(.borderless)
                .imageScale(.small)
                .foregroundStyle(.secondary)
                .help("Remove")
        }
        .font(.callout)
        .padding(.leading, 8)
        .padding(.trailing, 5)
        .padding(.vertical, 3)
        .background(.fill.tertiary, in: .rect(cornerRadius: 6))
    }
}
