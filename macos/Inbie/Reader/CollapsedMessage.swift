import InbieMail
import SwiftUI

struct CollapsedMessage: View {
    let message: Message
    let date: String
    /// Whether you wrote the message, which gets a rule in this color.
    let isSent: Bool
    /// The color of the rule beside a message you sent.
    let ruleColor: Color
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
                HStack(alignment: .firstTextBaseline, spacing: 6) {
                    if isSent {
                        SentCaption()
                    }
                    Text(date)
                        .font(.callout)
                        .monospacedDigit()
                        .foregroundStyle(.secondary)
                }
            }
            .modifier(SentRule(isShown: isSent, color: ruleColor))
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
    }
}
