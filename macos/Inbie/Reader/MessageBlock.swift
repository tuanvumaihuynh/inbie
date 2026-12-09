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
    /// Whether the message's remote images load: by the settings, its sender, or Load Images.
    var loadsRemoteImages = false
    /// Whether Always Load is offered, which only matters when trusted senders load images.
    var canTrustSenders = true

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            MessageHeader(sender: message.from, date: date, recipients: recipients, isSent: isSent)
            Divider()
            if !loadsRemoteImages, case .html(let markup) = message.body, RemoteContent.isPresent(in: markup) {
                RemoteContentBanner(
                    sender: message.from,
                    senderTrustDomain: message.senderTrustDomain,
                    loadImages: { model.loadRemoteContent(of: message) },
                    trust: canTrustSenders ? { alwaysLoad(from: $0) } : nil
                )
            }
            MessageBodyView(content: message.body, opensLinks: opensLinks, loadsRemoteImages: loadsRemoteImages) {
                [model, id = message.id] contentID in
                try await model.inlinePart(contentID, of: id)
            }
            AttachmentList(model: model, message: message)
        }
        .modifier(SentRule(isShown: isSent, color: ruleColor))
    }

    /// The message loads at once, also in Spam, where a trusted sender's mail still asks.
    private func alwaysLoad(from sender: String) {
        model.trustSender(sender)
        model.loadRemoteContent(of: message)
    }
}
