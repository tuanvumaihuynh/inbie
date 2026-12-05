import InbieMail
import SwiftUI

struct MessageBlock: View {
    let message: Message
    let date: String
    let recipients: RecipientLine

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            MessageHeader(sender: message.from, date: date, recipients: recipients)
            Divider()
            MessageBodyView(content: message.body)
            ForEach(message.attachments) { attachment in
                AttachmentCard(attachment: attachment)
            }
        }
    }
}
