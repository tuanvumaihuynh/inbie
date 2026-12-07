import InbieMail
import SwiftUI

/// The addresses a message can go out from: the accounts' own, then the ones Spaces cover.
struct IdentityMenuItems: View {
    let identities: [Identity]
    let spaces: [Space]
    /// The accounts' own addresses, lowercased; empty puts every address in one list.
    let accountAddresses: Set<String>
    @Binding var address: String

    var body: some View {
        let accounts = identities.filter { accountAddresses.contains($0.address.lowercased()) }
        let others = identities.filter { !accountAddresses.contains($0.address.lowercased()) }
        if accounts.isEmpty {
            items(others)
        } else {
            Section("Accounts") {
                items(accounts)
            }
            if !others.isEmpty {
                Section("Spaces") {
                    items(others)
                }
            }
        }
    }

    private func items(_ identities: [Identity]) -> some View {
        ForEach(identities) { identity in
            // A second text is the menu item's dimmed subtitle.
            Toggle(isOn: $address[isAddress: identity.address]) {
                Text(identity.address)
                if let space = spaces.first(where: { $0.id == identity.spaceID }) {
                    Text(space.name)
                } else if !identity.provider.isEmpty {
                    Text(identity.provider)
                }
            }
        }
    }
}

extension String {
    fileprivate subscript(isAddress other: String) -> Bool {
        get { caseInsensitiveCompare(other) == .orderedSame }
        // Choosing the checked item again keeps it.
        set { self = other }
    }
}
