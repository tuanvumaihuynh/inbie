import InbieMail
import SwiftUI

struct ReplyFromPill: View {
    @Bindable var draft: ReplyDraft
    let identities: [Identity]
    let spaces: [Space]

    private static let height: CGFloat = 22

    var body: some View {
        if draft.isFromUnlocked {
            HStack(spacing: 6) {
                Button("Lock From", systemImage: "lock.open", action: draft.lockFrom)
                    .labelStyle(.iconOnly)
                    .buttonStyle(.plain)
                Menu(draft.fromAddress.isEmpty ? "Choose Address" : draft.fromAddress) {
                    IdentityMenuItems(identities: identities, spaces: spaces, address: $draft.fromAddress)
                }
                .menuStyle(.button)
                .buttonStyle(.borderless)
                .foregroundStyle(.primary)
                .fixedSize()
            }
            .padding(.horizontal, 10)
            .frame(height: Self.height)
            .background(.fill.tertiary, in: .capsule)
        } else {
            Button(action: draft.unlockFrom) {
                Label(
                    draft.receivingAddress.isEmpty ? "Unknown address" : draft.receivingAddress,
                    systemImage: "lock.fill"
                )
                .labelStyle(.titleAndIcon)
                .font(.subheadline.weight(.medium))
                .imageScale(.small)
                .lineLimit(1)
                .truncationMode(.middle)
                .padding(.horizontal, 10)
                .frame(height: Self.height)
                .background(.tint.quaternary, in: .capsule)
                .contentShape(.capsule)
            }
            .buttonStyle(.plain)
            .foregroundStyle(.tint)
            .help("Locked to the address this mail came to. Click to choose another.")
        }
    }
}
