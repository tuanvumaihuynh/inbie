import Foundation
import InbieMail
import InbieMailMock

let referenceDate = Date(timeIntervalSinceReferenceDate: 820_000_000)

func makeStore() -> some MailStore {
    MockMailStore(now: referenceDate)
}

extension MailStore {
    func threadIDs(
        _ scope: MailScope,
        label: MailLabel.ID? = nil,
        unreadOnly: Bool = false,
        search: String? = nil
    ) async throws -> [MailThread.ID] {
        let query = ThreadQuery(scope: scope, labelID: label, unreadOnly: unreadOnly, searchText: search)
        return try await threads(matching: query).map(\.id)
    }

    func summary(_ id: MailThread.ID, in scope: MailScope = .allInboxes) async throws -> ThreadSummary? {
        try await threads(matching: ThreadQuery(scope: scope)).first { $0.id == id }
    }
}
