import InbieCompose
import InbieMail
import SwiftUI

/// To, Cc, Subject and From, as Apple Mail's New Message window lists them.
struct ComposeHeader: View {
    @Bindable var session: ComposeSession
    let identities: [Identity]
    let spaces: [Space]
    let accountAddresses: Set<String>
    @FocusState private var isToFocused: Bool

    var body: some View {
        VStack(spacing: 0) {
            FieldRow(title: "To:") {
                // Verbatim: a localized string would turn the address into a link.
                TextField(
                    "To",
                    text: $session.toText,
                    prompt: Text(verbatim: "Name or email").foregroundStyle(.tertiary)
                )
                .textFieldStyle(.plain)
                .focused($isToFocused)
            }
            FieldRow(title: "Cc:") {
                TextField("Cc", text: $session.ccText)
                    .textFieldStyle(.plain)
            }
            FieldRow(title: "Subject:") {
                if session.kind == .new {
                    TextField("Subject", text: $session.subject)
                        .textFieldStyle(.plain)
                } else {
                    // The core writes the subject of an answer.
                    Text(session.subject)
                        .lineLimit(1)
                        .textSelection(.enabled)
                        .accessibilityLabel("Subject: \(session.subject)")
                }
            }
            FieldRow(title: "From:") {
                from
            }
        }
        .onAppear {
            // An answer opens in the message; a new message, or a forward, in To.
            isToFocused = session.kind != .reply
        }
    }

    @ViewBuilder
    private var from: some View {
        if let lock = Binding(unwrapping: $session.fromLock) {
            HStack(spacing: 8) {
                ReplyFromPill(
                    lock: lock,
                    identities: identities,
                    spaces: spaces,
                    accountAddresses: accountAddresses
                )
                Text(lock.wrappedValue.isUnlocked ? "Alias unlocked" : "Locked to receiving alias")
                    .font(.subheadline)
                    .foregroundStyle(.tertiary)
            }
            .padding(.vertical, 4)
        } else {
            Menu {
                IdentityMenuItems(
                    identities: identities,
                    spaces: spaces,
                    accountAddresses: accountAddresses,
                    address: $session.fromAddress
                )
            } label: {
                Text(session.fromAddress.isEmpty ? "Choose Address" : session.fromAddress)
                if let space = spaceName(of: session.fromAddress) {
                    Text("· \(space)")
                        .foregroundStyle(.secondary)
                }
            }
            .accessibilityLabel("From")
            .fixedSize()
        }
    }

    private func spaceName(of address: String) -> String? {
        guard !accountAddresses.contains(address.lowercased()),
            let identity = identities.first(where: { $0.address.caseInsensitiveCompare(address) == .orderedSame })
        else {
            return nil
        }
        return spaces.first { $0.id == identity.spaceID }?.name
    }
}
