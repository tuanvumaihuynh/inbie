import InbieMail
import Testing

/// The app's Report Spam, Not Spam and Move to… each undo with the move they return.
struct SpamAndMoveUndoTests {
    @Test
    func reportsSpamAndUndoes() async throws {
        let store = makeStore()
        let before = try await store.thread(id: "work-planning")

        let move = try await store.setJunk(true, for: ["work-planning"])

        #expect(try await store.threadIDs(.mailbox(.junk)).contains("work-planning"))
        #expect(try await !store.threadIDs(.allInboxes).contains("work-planning"))

        try await store.undo(move)

        #expect(try await store.thread(id: "work-planning") == before)
        #expect(try await !store.threadIDs(.mailbox(.junk)).contains("work-planning"))
    }

    @Test
    func notSpamMovesBackToTheInboxAndUndoes() async throws {
        let store = makeStore()

        let move = try await store.setJunk(false, for: ["spam-partnership"])

        #expect(try await store.threadIDs(.allInboxes).contains("spam-partnership"))
        #expect(try await !store.threadIDs(.mailbox(.junk)).contains("spam-partnership"))

        try await store.undo(move)

        #expect(try await store.threadIDs(.mailbox(.junk)).contains("spam-partnership"))
        #expect(try await !store.threadIDs(.allInboxes).contains("spam-partnership"))
    }

    @Test
    func movesToAFolderOfItsAccountAndUndoes() async throws {
        let store = makeStore()
        let mailboxes = try await store.mailboxes()
        let summary = try #require(try await store.summary("personal-coffee"))
        let targets = MoveTarget.targets(forAccount: summary.accountID, among: mailboxes)
        let receipts = try #require(targets.first { $0.mailbox.name == "Receipts" })

        let move = try await store.move(["personal-coffee"], toMailbox: receipts.id)

        #expect(try await store.threadIDs(.mailboxID(receipts.id)).contains("personal-coffee"))
        #expect(try await !store.threadIDs(.allInboxes).contains("personal-coffee"))

        try await store.undo(move)

        #expect(try await !store.threadIDs(.mailboxID(receipts.id)).contains("personal-coffee"))
        #expect(try await store.threadIDs(.allInboxes).contains("personal-coffee"))
    }

    @Test
    func refusesAFolderOfAnotherAccount() async throws {
        let store = makeStore()
        let mailboxes = try await store.mailboxes()
        let summary = try #require(try await store.summary("personal-coffee"))
        let other = try #require(mailboxes.first { $0.role == nil && $0.accountID != summary.accountID })

        #expect(!MoveTarget.targets(forAccount: summary.accountID, among: mailboxes).contains { $0.id == other.id })
        #expect(!MoveTarget.accepts(other, threadOfAccount: summary.accountID))
        await #expect(throws: MailStoreError.self) {
            try await store.move(["personal-coffee"], toMailbox: other.id)
        }
    }
}
