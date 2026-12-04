import InbieMail
import Testing

struct SpaceCreationTests {
    @Test
    func createsASpaceAndReroutesMail() async throws {
        let store = makeStore()

        let space = try await store.createSpace(
            NewSpace(
                name: " Help Desk ",
                color: .pink,
                symbol: "star",
                routes: [Route(pattern: "support@lumenapp.test"), Route(pattern: "old@example.org")]
            )
        )

        #expect(space.name == "Help Desk")
        #expect(try await store.spaces().last == space)
        #expect(try await store.threadIDs(.space(space.id)).count == 5)
        #expect(try await store.threadIDs(.space("lumen")).count == 3)
        let identity = try await store.identities().first { $0.address == "support@lumenapp.test" }
        #expect(identity?.spaceID == space.id)
    }

    @Test(arguments: [
        ("  ", "new@example.org", MailStoreError.emptySpaceName),
        ("Again", "*@LumenApp.test", .routeTaken(pattern: "*@LumenApp.test", spaceName: "Lumen")),
    ])
    func refusesASpace(name: String, route: String, error: MailStoreError) async throws {
        let store = makeStore()
        let space = NewSpace(name: name, color: .blue, symbol: "star", routes: [Route(pattern: route)])

        await #expect(throws: error) {
            try await store.createSpace(space)
        }
        #expect(try await store.spaces().count == 4)
    }
}
