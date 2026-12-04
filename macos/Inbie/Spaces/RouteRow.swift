import InbieMail
import SwiftUI

struct RouteRow: View {
    let candidate: RouteCandidate
    /// The Space that already lists the address.
    let owner: Space?
    @Bindable var draft: NewSpaceDraft

    var body: some View {
        Toggle(isOn: $draft[routes: candidate.address]) {
            HStack(spacing: 8) {
                // Verbatim: a localized string would turn the address into a link.
                Text(verbatim: candidate.address)
                    .lineLimit(1)
                    .truncationMode(.middle)
                Spacer(minLength: 0)
                if let detail = owner?.name ?? candidate.provider {
                    Text(detail)
                        .font(.callout)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }
            }
            .frame(maxWidth: .infinity)
        }
        .toggleStyle(.checkbox)
        // A checked address that another Space has taken since stays enabled, so it can be unchecked.
        .disabled(owner != nil && !draft[routes: candidate.address])
        .padding(.horizontal, 10)
        .padding(.vertical, 7)
    }
}
