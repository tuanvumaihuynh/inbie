import InbieMail
import SwiftUI

/// An address mail came to, checked when the new Space takes it. One another Space lists is marked with
/// that Space and can't be taken.
struct ReceivedAddressRow: View {
    let address: ReceivedAddress
    let owner: Space?
    @Bindable var draft: NewSpaceDraft

    var body: some View {
        Toggle(isOn: $draft[routes: address.email]) {
            HStack(spacing: 8) {
                // Verbatim: a localized string would turn the address into a link.
                Text(verbatim: address.email)
                    .fontDesign(.monospaced)
                    .lineLimit(1)
                    .truncationMode(.middle)
                Spacer(minLength: 8)
                if let owner {
                    Text("In \(owner.name)")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .padding(.horizontal, 5)
                        .padding(.vertical, 1)
                        .background(.fill.tertiary, in: .rect(cornerRadius: 4))
                        .lineLimit(1)
                }
                Text(detail)
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .monospacedDigit()
                    .lineLimit(1)
            }
        }
        .toggleStyle(.checkbox)
        // A checked address another Space has taken since stays enabled, so it can be unchecked.
        .disabled(owner != nil && !draft[routes: address.email])
    }

    private var detail: String {
        let count = address.messageCount.formatted()
        guard let date = address.lastReceivedAt else {
            return count
        }
        return "\(count) · \(date.formatted(.relative(presentation: .named, unitsStyle: .abbreviated)))"
    }
}
