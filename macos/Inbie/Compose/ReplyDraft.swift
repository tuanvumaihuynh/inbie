import Foundation
import InbieMail
import Observation

/// The reply being written at the end of a thread.
@MainActor
@Observable
final class ReplyDraft: Identifiable {
    let threadID: MailThread.ID
    let messageID: Message.ID
    let receivingAddress: String
    private(set) var mode: Reply.Mode
    var fromAddress: String {
        didSet { problem = nil }
    }
    private(set) var isFromUnlocked = false
    var forwardText = ""
    var body = ""
    var problem: String?
    var isSending = false
    /// New each time the person asks to write, so the text area takes focus again.
    private(set) var focusRequest = UUID()
    @ObservationIgnored private let recipients: ReplyRecipients

    init(answering message: Message, mode: Reply.Mode, identities: [Identity]) {
        threadID = message.threadID
        messageID = message.id
        receivingAddress = message.deliveredTo
        fromAddress = message.deliveredTo
        self.mode = mode
        recipients = ReplyRecipients(message, identities: identities)
    }

    /// Empty for a forward until the person has typed an address.
    var to: [Address] {
        switch mode {
        case .reply:
            recipients.reply
        case .replyAll:
            recipients.replyAll
        case .forward:
            Address.list(typed: forwardText) ?? []
        }
    }

    var placeholder: String {
        let name = recipients.reply.first.map { $0.name ?? $0.email } ?? ""
        return switch mode {
        case .reply:
            "Reply to \(name)…"
        case .replyAll:
            "Reply All to \(name)…"
        case .forward:
            "Forward…"
        }
    }

    /// What Send hands to the store, or nil while there is nothing to send.
    var outgoing: Reply? {
        let text = body.trimmingCharacters(in: .whitespacesAndNewlines)
        let to = to
        guard !text.isEmpty, !to.isEmpty else {
            return nil
        }
        let isOtherAddress = fromAddress.caseInsensitiveCompare(receivingAddress) != .orderedSame
        return Reply(
            threadID: threadID,
            messageID: messageID,
            mode: mode,
            fromOverride: isFromUnlocked && isOtherAddress ? fromAddress : nil,
            to: to,
            body: text
        )
    }

    /// Nothing has been typed into it.
    var isUntouched: Bool {
        body.isEmpty && forwardText.isEmpty
    }

    func resume(as mode: Reply.Mode) {
        self.mode = mode
        focusRequest = UUID()
    }

    func unlockFrom() {
        isFromUnlocked = true
        problem = nil
    }

    func lockFrom() {
        isFromUnlocked = false
        fromAddress = receivingAddress
    }
}
