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

        try await store.deleteSpace(id: "lumen")

        #expect(try await store.spaces().map(\.id) == ["personal", "work", "kite"])
        #expect(try await store.threadIDs(.allInboxes) == inboxes)
        #expect(try await store.receivedAddresses().allSatisfy { $0.spaceID != "lumen" })
        await #expect(throws: MailStoreError.spaceNotFound("lumen")) {
            try await store.deleteSpace(id: "lumen")
        }
    }
}
