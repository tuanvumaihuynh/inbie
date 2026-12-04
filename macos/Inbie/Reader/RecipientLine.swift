import InbieMail

struct RecipientLine {
    var addresses: String
    var details: String

    init(_ message: Message, identities: [Identity], space: Space?) {
        let parts: [String?]
        // A sent message or a draft carries its own From as `deliveredTo`, so show who it goes to.
        if message.mailbox == .sent || message.mailbox == .drafts {
            addresses = message.to.map(\.email).joined(separator: ", ")
            parts = [space?.name]
        } else {
            addresses = message.deliveredTo
            let identity = try? Identity.sending(as: message.deliveredTo, among: identities)
            parts = [identity?.provider, space?.name]
        }
        details = parts.compactMap(\.self).map { " · \($0)" }.joined()
    }
}
