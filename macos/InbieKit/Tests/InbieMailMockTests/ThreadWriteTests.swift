import InbieMail
import Testing

struct ThreadWriteTests {
    @Test
    func marksThreadsSeenAndUnseen() async throws {
        let store = makeStore()

        try await store.setSeen(true, for: ["lumen-license", "kite-review"])
        #expect(try await store.unreadCounts().allInboxes == 10)

        try await store.setSeen(false, for: ["work-planning"])
        let thread = try await store.thread(id: "work-planning")
        #expect(thread.messages.map(\.isSeen) == [false, true])
        #expect(try await store.unreadCounts().allInboxes == 11)
    }

    @Test
    func flagsAndUnflagsThreads() async throws {
        let store = makeStore()

        try await store.setFlagged(true, for: ["work-planning"])
        let thread = try await store.thread(id: "work-planning")
        #expect(thread.messages.map(\.isFlagged) == [true, false])

        try await store.setFlagged(false, for: ["work-planning", "lumen-license"])
        #expect(try await store.threadIDs(.flagged) == ["kite-review"])
    }

    @Test
    func archivesInboxMessagesAndUndoes() async throws {
        let store = makeStore()
        let before = try await store.thread(id: "work-planning")

        let move = try await store.archive(["work-planning"])

        let archived = try await store.thread(id: "work-planning")
        #expect(archived.messages.map(\.mailbox) == [.archive, .sent])
        #expect(move.previousMailboxes == ["work-planning-1": .inbox])

        try await store.undo(move)
        #expect(try await store.thread(id: "work-planning") == before)
    }

    @Test
    func deletesEveryMessageAndUndoes() async throws {
        let store = makeStore()
        let before = try await store.thread(id: "work-planning")

        let move = try await store.delete(["work-planning", "lumen-license", "work-planning"])

        #expect(try await store.thread(id: "work-planning").messages.allSatisfy { $0.mailbox == .trash })
        #expect(try await store.threadIDs(.flagged) == ["kite-review"])
        #expect(try await store.threadIDs(.allInboxes).count == 23)

        try await store.undo(move)
        #expect(try await store.thread(id: "work-planning") == before)
        #expect(try await store.threadIDs(.allInboxes).count == 25)
    }

    @Test
    func changesNothingWhenAThreadIsMissing() async throws {
        let store = makeStore()

        await #expect(throws: MailStoreError.threadNotFound("missing")) {
            try await store.delete(["work-planning", "missing"])
        }
        #expect(try await store.threadIDs(.allInboxes).count == 25)
    }

    @Test
    func movesAThreadToASpaceAndBack() async throws {
        let store = makeStore()

        try await store.move(["old-account"], toSpace: "work")
        #expect(try await store.threadIDs(.space("work")).contains("old-account"))
        #expect(try await store.thread(id: "old-account").spaceOverride == "work")

        try await store.move(["old-account"], toSpace: nil)
        #expect(try await store.summary("old-account")?.spaceID == nil)
        #expect(try await store.threadIDs(.space("work")).count == 6)
    }

    @Test
    func refusesAnUnknownSpaceOrLabel() async {
        let store = makeStore()

        await #expect(throws: MailStoreError.spaceNotFound("missing")) {
            try await store.move(["old-account"], toSpace: "missing")
        }
        await #expect(throws: MailStoreError.labelNotFound("missing")) {
            try await store.updateLabels(of: ["old-account"], adding: ["missing"], removing: [])
        }
    }

    @Test
    func addsAndRemovesLabels() async throws {
        let store = makeStore()

        try await store.updateLabels(of: ["old-account"], adding: ["review", "people"], removing: ["updates"])

        #expect(try await store.summary("old-account")?.labelIDs == ["people", "review"])
    }

    @Test
    func aSenderRuleLabelsEveryMessageFromTheSender() async throws {
        let store = makeStore()

        try await store.addSenderRule(labelID: "clients", sender: "Jane.Smith@example.org")

        #expect(
            try await store.threadIDs(.allInboxes, label: "clients") == [
                "lumen-license", "work-contract", "personal-trip",
            ])
        let messages = try await store.thread(id: "lumen-license").messages
        #expect(messages.map { $0.labelIDs.contains("clients") } == [true, false, true])
    }
}
