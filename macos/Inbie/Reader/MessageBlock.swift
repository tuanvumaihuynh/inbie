import InbieMail
import SwiftUI

struct MessageBlock: View {
    let model: MailModel
    let message: Message
    let date: String
    let recipients: RecipientLine
    /// Whether you wrote the message, which gets a rule in this color.
    let isSent: Bool
    /// The color of the rule beside a message you sent.
    let ruleColor: Color
    /// Links in mail marked as spam stay shut.
    var opensLinks = true
    /// Whether the settings load the message's remote images without asking.
    var loadsRemoteImages = false
    /// Load Images loads them for this message only, until it closes.
    @State private var loadsRemoteImagesOnce = false

    var body: some View {
        let loadsImages = loadsRemoteImages || loadsRemoteImagesOnce
        VStack(alignment: .leading, spacing: 18) {
            MessageHeader(sender: message.from, date: date, recipients: recipients, isSent: isSent)
            Divider()
            if !loadsImages, case .html(let markup) = message.body, RemoteContent.isPresent(in: markup) {
                RemoteContentBanner {
                    loadsRemoteImagesOnce = true
                }
            }
            MessageBodyView(content: message.body, opensLinks: opensLinks, loadsRemoteImages: loadsImages) {
                [model, id = message.id] contentID in
                try await model.inlinePart(contentID, of: id)
            }
            AttachmentList(model: model, message: message)
        }
        .modifier(SentRule(isShown: isSent, color: ruleColor))
    }
}
