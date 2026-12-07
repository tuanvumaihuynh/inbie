import InbieMail
import SwiftUI

/// One of a Space's routes on its Settings page, with the button that takes it out.
struct SpaceRouteRow: View {
    let route: Route
    let remove: () -> Void

    var body: some View {
        HStack(spacing: 6) {
            // Verbatim: a localized string would turn the address into a link.
            Text(verbatim: route.pattern)
                .fontDesign(.monospaced)
                .textSelection(.enabled)
                .lineLimit(1)
                .truncationMode(.middle)
            if route.isWildcard {
                WildcardTag()
            }
            Spacer(minLength: 8)
            Button("Remove", action: remove)
                .buttonStyle(.borderless)
                .foregroundStyle(.secondary)
                .accessibilityLabel("Remove \(route.pattern)")
        }
    }
}
