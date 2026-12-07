import InbieMail

/// Who an answer to a message goes to.
public struct ReplyRecipients {
    public var reply: [Address]
    public var replyAll: [Address]

    public init(_ message: Message, identities: [Identity]) {
        func isOwn(_ address: Address) -> Bool {
            address.email.caseInsensitiveCompare(message.deliveredTo) == .orderedSame
                || (try? Identity.sending(as: address.email, among: identities)) != nil
        }
        let others = message.to.filter { !isOwn($0) }
        if message.mailbox == .sent {
            reply = message.to
            replyAll = others.isEmpty ? message.to : others
        } else {
            reply = [message.from]
            replyAll = reply + others.filter { $0.email.caseInsensitiveCompare(message.from.email) != .orderedSame }
        }
    }
}
