import Foundation
import InbieMail
import Observation

/// The new message being written in the sheet.
@MainActor
@Observable
final class ComposeDraft: Identifiable {
    var fromAddress: String {
        didSet { problem = nil }
    }
    var recipientText = ""
    var subject = ""
    var body = ""
    var problem: String?
    var isSending = false

    init(fromAddress: String) {
        self.fromAddress = fromAddress
    }

    /// What Send hands to the store, or nil until there is an address to send from and one to send to.
    var outgoing: OutgoingMessage? {
        guard !fromAddress.isEmpty, let to = Address.list(typed: recipientText) else {
            return nil
        }
        return OutgoingMessage(from: fromAddress, to: to, subject: subject, body: body)
    }
}
