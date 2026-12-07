import InbieCompose
import InbieMail
import SwiftUI

/// The From of an answer: the address the mail came to, locked until clicked.
struct ReplyFromPill: View {
    @Binding var lock: FromLock
    let identities: [Identity]
    let spaces: [Space]
    let accountAddresses: Set<String>

    private static let height: CGFloat = 22

    var body: some View {
        if lock.isUnlocked {
            HStack(spacing: 6) {
                Button("Lock From", systemImage: "lock.open") {
                    lock.lock()
                }
                .labelStyle(.iconOnly)
                .buttonStyle(.plain)
                .help("Go back to the address this mail came to.")
                Menu(lock.chosenAddress.isEmpty ? "Choose Address" : lock.chosenAddress) {
                    IdentityMenuItems(
                        identities: identities,
                        spaces: spaces,
                        accountAddresses: accountAddresses,
                        address: $lock.chosenAddress
                    )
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
            Button {
                lock.unlock()
            } label: {
                Label(
                    lock.receivingAddress.isEmpty ? "Unknown address" : lock.receivingAddress,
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
