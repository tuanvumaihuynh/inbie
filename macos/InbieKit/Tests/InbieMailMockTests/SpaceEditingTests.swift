import InbieMail
import Testing

struct SpaceEditingTests {
    @Test
    func updatesColorSymbolAndRoutes() async throws {
        let store = makeStore()
        var work = try #require(try await store.spaces().first { $0.id == "work" })
        work.color = .indigo
        work.symbol = "bolt"
        work.routes.append(Route(pattern: "old@example.org"))

        let updated = try await store.updateSpace(work)

        #expect(updated == work)
        #expect(try await store.spaces().first { $0.id == "work" } == work)
        #expect(try await store.threadIDs(.space("work")).count > 0)
        let received = try await store.receivedAddresses().first { $0.email == "old@example.org" }
        #expect(received?.spaceID == "work")
    }

    @Test
    func refusesARouteAnotherSpaceLists() async throws {
        let store = makeStore()
        var work = try #require(try await store.spaces().first { $0.id == "work" })
        work.routes.append(Route(pattern: "john@example.com"))

        await #expect(throws: MailStoreError.routeTaken(pattern: "john@example.com", spaceName: "Personal")) {
            try await store.updateSpace(work)
        }
        #expect(try await store.spaces().first { $0.id == "work" }?.routes.count == 1)
    }

    @Test
    func deletingASpaceLeavesItsMailInAllInboxes() async throws {
        let store = makeStore()
        let inboxes = try await store.threadIDs(.allInboxes)

        try await store.deleteSpace(id: "lumen", deletingInner: false)

        #expect(try await store.spaces().map(\.id) == ["personal", "work", "kite"])
        #expect(try await store.threadIDs(.allInboxes) == inboxes)
        #expect(try await store.receivedAddresses().allSatisfy { $0.spaceID != "lumen" })
        await #expect(throws: MailStoreError.spaceNotFound("lumen")) {
            try await store.deleteSpace(id: "lumen", deletingInner: false)
        }
    }

    @Test
    func aSpaceShowsTheMailOfTheSpacesInsideIt() async throws {
        let store = makeStore()
        let work = try await store.threadIDs(.space("work"))
        let lumen = try await store.threadIDs(.space("lumen"))
        let before = try await store.unreadCounts()
        var inner = try #require(try await store.spaces().first { $0.id == "lumen" })
        inner.parentID = "work"

        _ = try await store.updateSpace(inner)

        #expect(Set(try await store.threadIDs(.space("work"))) == Set(work + lumen))
        #expect(try await store.threadIDs(.space("lumen")) == lumen)
        let after = try await store.unreadCounts()
        #expect(
            after.spaces["work", default: 0] == before.spaces["work", default: 0] + before.spaces["lumen", default: 0])
        #expect(after.spaces["lumen"] == before.spaces["lumen"])
    }

    @Test
    func nestsOneLevelDeep() async throws {
        let store = makeStore()
        var lumen = try #require(try await store.spaces().first { $0.id == "lumen" })
        lumen.parentID = "work"
        _ = try await store.updateSpace(lumen)

        var kite = try #require(try await store.spaces().first { $0.id == "kite" })
        kite.parentID = "lumen"
        await #expect(throws: MailStoreError.self) {
            try await store.updateSpace(kite)
        }

        var work = try #require(try await store.spaces().first { $0.id == "work" })
        work.parentID = "personal"
        await #expect(throws: MailStoreError.self) {
            try await store.updateSpace(work)
        }
        #expect(try await store.spaces().first { $0.id == "work" }?.parentID == nil)
    }

    @Test(arguments: [false, true])
    func deletingAnOuterSpace(deletingInner: Bool) async throws {
        let store = makeStore()
        var lumen = try #require(try await store.spaces().first { $0.id == "lumen" })
        lumen.parentID = "work"
        _ = try await store.updateSpace(lumen)

        try await store.deleteSpace(id: "work", deletingInner: deletingInner)

        let spaces = try await store.spaces()
        #expect(!spaces.contains { $0.id == "work" })
        if deletingInner {
            #expect(!spaces.contains { $0.id == "lumen" })
        } else {
            #expect(spaces.first { $0.id == "lumen" }?.parentID == nil)
        }
    }
}
