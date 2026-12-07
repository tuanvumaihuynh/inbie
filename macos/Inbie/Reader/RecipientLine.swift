import InbieMail

struct RecipientLine {
    var addresses: String
    var details: String

    init(_ message: Message, identities: [Identity], space: Space?) {
        let parts: [String?]
        // A sent message or a draft carries its own From as `deliveredTo`, so show who it goes to.
        // Mail whose receiving address is unknown shows its To as well.
        if message.mailbox == .sent || message.mailbox == .drafts || message.deliveredTo.isEmpty {
            addresses = message.to.map(\.email).joined(separator: ", ")
            parts = [space?.name]
        } else {
            addresses = message.deliveredTo
            let identity = try? Identity.sending(as: message.deliveredTo, among: identities)
            parts = [identity?.provider, space?.name]
        }
        details = parts.compactMap(\.self).filter { !$0.isEmpty }.map { " · \($0)" }.joined()
    }
}
