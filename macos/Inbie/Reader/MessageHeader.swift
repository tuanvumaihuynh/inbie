import InbieMail
import SwiftUI

struct MessageHeader: View {
    let sender: Address
    let date: String
    let recipients: RecipientLine
    let isSent: Bool

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            Avatar(address: sender, diameter: 38)
            VStack(alignment: .leading, spacing: 3) {
                HStack(alignment: .firstTextBaseline, spacing: 6) {
                    Text(sender.name ?? sender.email)
                        .fontWeight(.semibold)
                        .lineLimit(1)
                    if sender.name != nil {
                        Text(verbatim: "<\(sender.email)>")
                            .font(.callout)
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                    Spacer(minLength: 12)
                    if isSent {
                        SentCaption()
                    }
                    Text(date)
                        .font(.callout)
                        .monospacedDigit()
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .layoutPriority(1)
                }
                Text(
                    "To: \(Text(verbatim: recipients.addresses).fontWeight(.medium).foregroundStyle(.primary))\(Text(verbatim: recipients.details).foregroundStyle(.secondary))"
                )
                .font(.callout)
                .foregroundStyle(.secondary)
            }
            .textSelection(.enabled)
        }
    }
}
