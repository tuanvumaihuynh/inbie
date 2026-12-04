import InbieMail
import SwiftUI

struct CollapsedMessage: View {
    let message: Message
    let date: String
    let expand: () -> Void

    var body: some View {
        Button(action: expand) {
            HStack(spacing: 12) {
                Avatar(address: message.from, diameter: 24)
                    .frame(width: 38)
                Text(message.from.name ?? message.from.email)
                    .fontWeight(.semibold)
                    .lineLimit(1)
                Text(message.body.plainText.split(whereSeparator: \.isWhitespace).joined(separator: " "))
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                    .frame(maxWidth: .infinity, alignment: .leading)
                Text(date)
                    .font(.callout)
                    .monospacedDigit()
                    .foregroundStyle(.secondary)
            }
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
    }
}
