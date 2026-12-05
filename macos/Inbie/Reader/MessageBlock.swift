import InbieMail
import SwiftUI

struct MessageBlock: View {
    let message: Message
    let date: String
    let recipients: RecipientLine
    /// The color of the rule beside a message you sent.
    let ruleColor: Color

    var body: some View {
        let isSent = message.mailbox == .sent
        VStack(alignment: .leading, spacing: 18) {
            MessageHeader(sender: message.from, date: date, recipients: recipients, isSent: isSent)
            Divider()
            MessageBodyView(content: message.body)
            ForEach(message.attachments) { attachment in
                AttachmentCard(attachment: attachment)
            }
        }
        .modifier(SentRule(isShown: isSent, color: ruleColor))
    }
}
