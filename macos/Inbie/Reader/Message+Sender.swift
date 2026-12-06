import InbieMail

extension Message {
    /// Mail you sent to yourself sits in the inbox too, so its sender says it is yours.
    func isWritten(byOneOf identities: [Identity]) -> Bool {
        mailbox == .sent || identities.contains { Route(pattern: $0.address).matches(from.email) }
    }
}
