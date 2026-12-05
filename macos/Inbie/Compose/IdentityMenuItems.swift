import InbieMail
import SwiftUI

struct IdentityMenuItems: View {
    let identities: [Identity]
    let spaces: [Space]
    @Binding var address: String

    var body: some View {
        ForEach(identities) { identity in
            // A second text is the menu item's dimmed subtitle.
            Toggle(isOn: $address[isAddress: identity.address]) {
                Text(identity.address)
                if let space = spaces.first(where: { $0.id == identity.spaceID }) {
                    Text(space.name)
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
