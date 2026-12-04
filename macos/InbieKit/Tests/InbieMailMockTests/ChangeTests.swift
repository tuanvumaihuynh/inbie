import InbieMail
import Testing

@Suite(.timeLimit(.minutes(1)))
struct ChangeTests {
    @Test
    func tellsEverySubscriberAboutEachWrite() async throws {
        let store = makeStore()
        var first = store.changes().makeAsyncIterator()
        var second = store.changes().makeAsyncIterator()

        try await store.setSeen(true, for: ["kite-review"])
        let move = try await store.archive(["kite-review"])
        try await store.undo(move)

        for _ in 1...3 {
            #expect(await first.next(isolation: #isolation) != nil)
            #expect(await second.next(isolation: #isolation) != nil)
        }
    }

    @Test
    func finishesWhenTheStoreGoesAway() async {
        var changes = makeStore().changes().makeAsyncIterator()

        #expect(await changes.next(isolation: #isolation) == nil)
    }
}
