import Foundation
import InbieMail
import InbieMailMock

let referenceDate = Date(timeIntervalSinceReferenceDate: 820_000_000)

func makeStore(sendDelay: Duration = .zero) -> some MailStore {
    MockMailStore(now: referenceDate, sendDelay: sendDelay)
}

extension MailStore {
    func threadIDs(
        _ scope: MailScope,
        label: MailLabel.ID? = nil,
        unreadOnly: Bool = false,
        search: String? = nil
    ) async throws -> [MailThread.ID] {
        let query = ThreadQuery(scope: scope, labelID: label, unreadOnly: unreadOnly, searchText: search)
        return try await threads(matching: query, page: nil).threads.map(\.id)
    }

    func summary(_ id: MailThread.ID, in scope: MailScope = .allInboxes) async throws -> ThreadSummary? {
        try await threads(matching: ThreadQuery(scope: scope), page: nil).threads.first { $0.id == id }
    }

    /// The thread that holds a message the store has sent.
    func sentThread(of message: OutboxMessage) async throws -> MailThread {
        for id in try await threadIDs(.mailbox(.sent)) {
            let thread = try await thread(id: id)
            if thread.messages.contains(where: { $0.id == message.id }) {
                return thread
            }
        }
        throw MailStoreError.messageNotFound(message.id)
    }
}
