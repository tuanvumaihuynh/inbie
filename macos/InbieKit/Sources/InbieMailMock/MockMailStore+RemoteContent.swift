import Foundation
import InbieMail

extension MockMailStore {
    public func allowRemoteContent(inMessage id: Message.ID) throws {
        guard
            let threadID = storedThreads.values.first(where: { $0.messages.contains { $0.id == id } })?.id,
            let index = storedThreads[threadID]?.messages.firstIndex(where: { $0.id == id })
        else {
            throw MailStoreError.messageNotFound(id)
        }
        storedThreads[threadID]?.messages[index].allowsRemoteContent = true
    }

    public func trustSender(_ sender: String) throws -> TrustedSender {
        var sender = sender.trimmingCharacters(in: .whitespaces).lowercased()
        if sender.hasPrefix("@") {
            sender.removeFirst()
        }
        let host = sender.split(separator: "@", omittingEmptySubsequences: false).last ?? ""
        guard !sender.contains(" "), host.contains("."), sender.split(separator: "@").count <= 2 else {
            throw MailStoreError.rejected("A trusted sender is an email address or a domain such as example.com.")
        }
        if !sender.contains("@") {
            sender = Self.trustDomain(ofHost: sender)
        }
        let trusted = storedTrustedSenders[sender] ?? TrustedSender(sender: sender, trustedAt: currentDate)
        storedTrustedSenders[sender] = trusted
        return trusted
    }

    public func trustedSenders() -> [TrustedSender] {
        storedTrustedSenders.values.sorted { $0.sender < $1.sender }
    }

    public func removeTrustedSender(_ sender: TrustedSender.ID) {
        storedTrustedSenders[sender] = nil
    }

    /// The thread with each message's sender trusted as the core trusts it: a trusted address or
    /// domain, an address mail was sent to, or one of the person's own.
    func markingTrustedSenders(in thread: MailThread) -> MailThread {
        let sent = storedThreads.values.flatMap(\.messages).filter { $0.mailbox == .sent }
        let known = Set(
            (storedIdentities.map(\.address) + sent.flatMap { ($0.to + $0.cc).map(\.email) + [$0.from.email] })
                .map { $0.lowercased() })
        var thread = thread
        for index in thread.messages.indices {
            let email = thread.messages[index].from.email.lowercased()
            thread.messages[index].isFromTrustedSender =
                known.contains(email) || storedTrustedSenders.values.contains { $0.covers(email) }
            let host = thread.messages[index].from.domain
            thread.messages[index].senderTrustDomain = host.contains(".") ? Self.trustDomain(ofHost: host) : ""
        }
        return thread
    }

    /// The last two labels of `host`, which stand in for the registrable domain the core finds by the
    /// public suffix list.
    private static func trustDomain(ofHost host: String) -> String {
        host.split(separator: ".").suffix(2).joined(separator: ".")
    }
}
