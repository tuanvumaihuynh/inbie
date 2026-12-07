import InbieMail
import Testing

struct QueryTests {
    @Test(arguments: [
        (MailScope.allInboxes, 25),
        (.space("personal"), 5),
        (.space("work"), 6),
        (.space("lumen"), 6),
        (.space("kite"), 6),
        (.flagged, 2),
        (.mailbox(.inbox), 25),
        (.mailbox(.sent), 8),
        (.mailbox(.drafts), 2),
        (.mailbox(.archive), 4),
        (.mailbox(.trash), 3),
        (.mailbox(.all), 0),
        (.mailbox(.junk), 3),
        (.mailboxID("1-junk"), 2),
        (.mailboxID("2-junk"), 1),
        (.mailboxID("1-receipts"), 2),
        (.mailboxID("1-inbox"), 19),
        (.mailboxID("2-inbox"), 6),
        (.mailboxID("1-all"), 26),
        (.mailboxID("2-export"), 0),
    ])
    func listsTheThreadsOfAScope(scope: MailScope, count: Int) async throws {
        #expect(try await makeStore().threadIDs(scope).count == count)
    }

    @Test
    func flaggedLeavesOutTheTrash() async throws {
        let store = makeStore()

        #expect(try await store.threadIDs(.flagged) == ["lumen-license", "kite-review"])
        #expect(try await store.summary("trash-venue", in: .mailbox(.trash))?.isFlagged == true)
    }

    @Test
    func summarizesTheLatestMessageInScope() async throws {
        let store = makeStore()
        let inbox = try #require(try await store.summary("work-planning"))
        let sent = try #require(try await store.summary("work-planning", in: .mailbox(.sent)))

        #expect(inbox.sender.email == "priya.nair@northwind.test")
        #expect(sent.sender.email == "john.doe@northwind.test")
        #expect(sent.date > inbox.date)
        #expect(sent.subject == "Planning notes for next sprint")
        #expect(sent.snippet.hasPrefix("Looks right to me."))
        #expect(sent.messageCount == 2)
        #expect(sent.spaceID == "work")
        #expect(inbox.labelIDs == ["people", "sprint"])
    }

    @Test
    func aParentLabelIncludesItsChildren() async throws {
        let store = makeStore()

        #expect(try await store.threadIDs(.allInboxes, label: "work") == ["work-contract", "work-offsite"])
        #expect(try await store.threadIDs(.allInboxes, label: "clients") == ["work-contract"])
    }

    @Test
    func unreadOnlyKeepsUnreadThreads() async throws {
        let store = makeStore()

        #expect(try await store.threadIDs(.allInboxes, unreadOnly: true).count == 12)
        #expect(try await store.threadIDs(.mailbox(.trash), unreadOnly: true) == ["trash-prize"])
    }

    @Test(arguments: [
        ("DANA whitfield", ["lumen-invoice"]),
        ("ledgerleaf.test", ["lumen-payout", "lumen-code"]),
        ("connection pool", ["work-pool"]),
        ("canoe", ["personal-trip"]),
        ("Vulnerability Check", ["kite-ci"]),
        ("ops@kitemail", ["kite-incident"]),
        ("payout", ["lumen-payout"]),
        ("clients", ["work-contract"]),
        ("<strong>", []),
    ])
    func searches(text: String, ids: [String]) async throws {
        #expect(try await makeStore().threadIDs(.allInboxes, search: text) == ids)
    }

    @Test
    func searchComposesWithScopeLabelAndUnread() async throws {
        let store = makeStore()

        #expect(try await store.threadIDs(.space("lumen"), search: "seat") == ["lumen-license", "lumen-invoice"])
        #expect(try await store.threadIDs(.space("work"), search: "seat").isEmpty)
        #expect(try await store.threadIDs(.space("lumen"), label: "invoice", search: "seat") == ["lumen-invoice"])
        #expect(try await store.threadIDs(.space("lumen"), unreadOnly: true, search: "refund").isEmpty)
        #expect(try await store.threadIDs(.space("lumen"), search: "refund") == ["lumen-refund"])
        #expect(try await store.threadIDs(.space("lumen"), search: "  ").count == 6)
    }

    @Test
    func countsUnreadThreads() async throws {
        let counts = try await makeStore().unreadCounts()

        #expect(counts.allInboxes == 12)
        #expect(counts.spaces == ["personal": 2, "work": 3, "lumen": 3, "kite": 4])
        #expect(counts.flagged == 2)
        #expect(counts.mailboxes == [.inbox: 12, .archive: 1, .trash: 1, .junk: 2])
    }

    @Test
    func failsForAMissingThread() async {
        await #expect(throws: MailStoreError.threadNotFound("missing")) {
            try await makeStore().thread(id: "missing")
        }
    }
}
