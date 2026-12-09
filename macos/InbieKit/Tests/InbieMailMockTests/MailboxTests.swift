import InbieMail
import InbieMailMock
import Testing

struct MailboxTests {
    @Test
    func listsGmailLabelsAndIMAPFoldersNested() async throws {
        let mailboxes = try await makeStore().mailboxes()
        let outline = MailboxNode.outline(of: mailboxes)

        let work = try #require(outline.first { $0.id == "1-work" })
        #expect(work.children?.map(\.id) == ["1-clients"])
        #expect(work.children?.first?.children?.map(\.id) == ["1-acme"])
        let taxes = try #require(outline.first { $0.id == "2-taxes" })
        #expect(taxes.children?.map(\.mailbox.path) == ["Taxes/2026"])
        #expect(mailboxes.filter { $0.role == .junk }.map(\.name) == ["Spam", "Junk"])
    }

    @Test
    func countsTheThreadsOfEachMailbox() async throws {
        let mailboxes = try await makeStore().mailboxes()
        let spam = try #require(mailboxes.first { $0.id == "1-junk" })
        let acme = try #require(mailboxes.first { $0.id == "1-acme" })

        #expect((spam.unreadCount, spam.totalCount) == (2, 2))
        #expect((acme.unreadCount, acme.totalCount) == (1, 1))
    }

    @Test
    func movesToAGmailLabelAndUndoes() async throws {
        let store = makeStore()

        let move = try await store.move(["personal-coffee"], toMailbox: "1-travel")

        #expect(move.messages.allSatisfy { $0.labelID == "1-travel" })
        #expect(try await store.threadIDs(.mailboxID("1-travel")).contains("personal-coffee"))
        #expect(try await !store.threadIDs(.allInboxes).contains("personal-coffee"))

        try await store.undo(move)

        #expect(try await !store.threadIDs(.mailboxID("1-travel")).contains("personal-coffee"))
        #expect(try await store.threadIDs(.allInboxes).contains("personal-coffee"))
    }

    @Test
    func movesToAnIMAPFolderAndBackOut() async throws {
        let store = makeStore()

        let toExport = try await store.move(["archive-kickoff"], toMailbox: "2-export")

        #expect(toExport.messages.map(\.mailboxID) == ["2-projects"])
        #expect(try await store.threadIDs(.mailboxID("2-export")) == ["archive-kickoff"])
        #expect(try await store.threadIDs(.mailboxID("2-projects")).isEmpty)

        try await store.undo(toExport)

        #expect(try await store.threadIDs(.mailboxID("2-export")).isEmpty)
        #expect(try await store.threadIDs(.mailboxID("2-projects")) == ["archive-kickoff"])
    }

    @Test
    func refusesAMailboxOfAnotherAccount() async throws {
        await #expect(throws: MailStoreError.rejected("Mail can only move to a mailbox of its own account.")) {
            try await makeStore().move(["work-planning"], toMailbox: "1-travel")
        }
        await #expect(throws: MailStoreError.mailboxNotFound("nowhere")) {
            try await makeStore().move(["work-planning"], toMailbox: "nowhere")
        }
    }

    @Test
    func reportsSpamAndUndoes() async throws {
        let store = makeStore()

        let move = try await store.setJunk(true, for: ["personal-coffee"])

        #expect(try await store.threadIDs(.mailbox(.junk)).contains("personal-coffee"))
        #expect(try await !store.threadIDs(.allInboxes).contains("personal-coffee"))
        #expect(try await store.unreadCounts().mailboxes[.junk] == 3)

        try await store.undo(move)

        #expect(try await !store.threadIDs(.mailbox(.junk)).contains("personal-coffee"))
        #expect(try await store.threadIDs(.allInboxes).contains("personal-coffee"))
    }

    @Test
    func notSpamGoesBackToTheInbox() async throws {
        let store = makeStore()

        let move = try await store.setJunk(false, for: ["spam-partnership"])

        #expect(move.previousMailboxes == ["spam-partnership-1": .junk])
        #expect(try await store.threadIDs(.mailboxID("1-inbox")).contains("spam-partnership"))
    }

    @Test
    func listsTheAddressesMailCameTo() async throws {
        let addresses = try await makeStore().receivedAddresses()

        let support = try #require(addresses.first { $0.email == "support@lumenapp.test" })
        #expect(support.spaceID == "lumen")
        #expect(addresses.first { $0.email == "old@example.org" }?.spaceID == nil)
        #expect(addresses.map(\.messageCount) == addresses.map(\.messageCount).sorted(by: >))
    }

    @Test
    func editsAndDeletesASpace() async throws {
        let store = makeStore()
        var work = try #require(try await store.spaces().first { $0.id == "work" })
        work.routes.append(Route(pattern: "*@northwind.dev"))

        _ = try await store.updateSpace(work)
        #expect(try await store.spaces().first { $0.id == "work" }?.routes.count == 2)

        work.routes = [Route(pattern: "*@LumenApp.test")]
        await #expect(throws: MailStoreError.routeTaken(pattern: "*@LumenApp.test", spaceName: "Lumen")) {
            try await store.updateSpace(work)
        }

        try await store.deleteSpace(id: "work", deletingInner: false)
        #expect(try await store.spaces().allSatisfy { $0.id != "work" })
        await #expect(throws: MailStoreError.spaceNotFound("work")) {
            try await store.deleteSpace(id: "work", deletingInner: false)
        }
    }
}
