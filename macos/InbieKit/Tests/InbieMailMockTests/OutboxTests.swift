import InbieMail
import Testing

@Suite(.timeLimit(.minutes(1)))
struct OutboxTests {
    @Test
    func holdsAMessageUntilTheDelayHasPassed() async throws {
        let store = makeStore(sendDelay: .milliseconds(50))
        var outbox = store.outbox().makeAsyncIterator()
        var changes = store.changes().makeAsyncIterator()
        #expect(await outbox.next(isolation: #isolation) == [])

        let queued = try await store.send(message(to: "jane@example.com"))

        #expect(await outbox.next(isolation: #isolation) == [queued])
        #expect(await changes.next(isolation: #isolation) != nil)
        #expect(await outbox.next(isolation: #isolation) == [])
        #expect(try await store.sentThread(of: queued).messages.count == 1)
        await #expect(throws: MailStoreError.alreadySent) {
            try await store.cancelSend(queued.id)
        }
    }

    @Test
    func cancellingDropsTheMessage() async throws {
        let store = makeStore(sendDelay: .milliseconds(200))
        let before = try await store.thread(id: "lumen-invoice")

        let queued = try await store.reply(
            Reply(
                threadID: "lumen-invoice",
                messageID: "lumen-invoice-1",
                mode: .reply,
                to: [Address(email: "dana@harborpine.test")],
                body: "Thanks"
            )
        )
        #expect(try await store.thread(id: "lumen-invoice") == before)
        try await store.cancelSend(queued.id)

        try await Task.sleep(for: .milliseconds(400))
        #expect(try await store.thread(id: "lumen-invoice") == before)
        var outbox = store.outbox().makeAsyncIterator()
        #expect(await outbox.next(isolation: #isolation) == [])
    }

    @Test
    func startsWithWhatIsWaiting() async throws {
        let store = makeStore(sendDelay: .seconds(60))
        let queued = try await store.send(message(to: "jane@example.com"))

        var outbox = store.outbox().makeAsyncIterator()

        #expect(await outbox.next(isolation: #isolation) == [queued])
        try await store.cancelSend(queued.id)
        #expect(await outbox.next(isolation: #isolation) == [])
    }

    @Test
    func keepsARefusedMessageUntilItIsDiscarded() async throws {
        let store = makeStore()
        let queued = try await store.send(message(to: "jane@nowhere.invalid"))
        var outbox = store.outbox().makeAsyncIterator()

        let held = try #require(await outbox.next(isolation: #isolation)?.first)

        #expect(held.id == queued.id)
        #expect(held.isFailed)
        #expect(held.problem == "The server refused jane@nowhere.invalid.")
        try await store.cancelSend(queued.id)
        #expect(await outbox.next(isolation: #isolation) == [])
    }

    private func message(to email: String) -> OutgoingMessage {
        OutgoingMessage(from: "hello@kitemail.test", to: [Address(email: email)], subject: "Hello", body: "Hi")
    }
}
