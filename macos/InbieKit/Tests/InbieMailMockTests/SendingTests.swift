import InbieMail
import Testing

struct SendingTests {
    @Test
    func sendsANewMessage() async throws {
        let store = makeStore()

        let sent = try await store.send(
            OutgoingMessage(
                from: "hello@kitemail.test",
                to: [Address(email: "jane@example.com")],
                subject: "Hello",
                body: "Hi Jane"
            )
        )

        #expect(sent.from == "hello@kitemail.test")
        #expect(sent.subject == "Hello")
        let thread = try await store.sentThread(of: sent)
        let message = try #require(thread.messages.first)
        #expect(message.mailbox == .sent)
        #expect(message.from == Address(name: "John at Kite", email: "hello@kitemail.test"))
        #expect(message.date >= referenceDate)
        #expect(try await store.threadIDs(.mailbox(.sent)).first == thread.id)
        #expect(try await store.summary(thread.id, in: .mailbox(.sent))?.spaceID == "kite")
        #expect(try await store.threadIDs(.allInboxes).count == 25)
    }

    @Test(arguments: [
        ("lumen-license", "lumen-license-3", "support@lumenapp.test"),
        ("lumen-invoice", "lumen-invoice-1", "billing@lumenapp.test"),
        ("lumen-license", "lumen-license-2", "support@lumenapp.test"),
    ])
    func locksFromToTheReceivingAddress(threadID: String, messageID: String, from: String) async throws {
        let store = makeStore()
        let count = try await store.thread(id: threadID).messages.count

        let sent = try await store.reply(reply(to: messageID, in: threadID))

        #expect(sent.from == from)
        let thread = try await store.thread(id: threadID)
        #expect(thread.messages.count == count + 1)
        let message = try #require(thread.messages.last)
        #expect(message.id == sent.id)
        #expect(message.from.email == from)
        #expect(message.mailbox == .sent)
        #expect(try await store.summary(threadID)?.spaceID == "lumen")
    }

    @Test(arguments: [
        (Reply.Mode.reply, "Re: VAT invoice needed for 3 seats"),
        (.replyAll, "Re: VAT invoice needed for 3 seats"),
        (.forward, "Fwd: VAT invoice needed for 3 seats"),
    ])
    func prefixesTheSubject(mode: Reply.Mode, subject: String) async throws {
        let sent = try await makeStore().reply(reply(to: "lumen-invoice-1", in: "lumen-invoice", mode: mode))

        #expect(sent.subject == subject)
    }

    @Test
    func repliesFromAnOverride() async throws {
        let store = makeStore()

        let sent = try await store.reply(reply(to: "old-account-1", in: "old-account", from: "jd@johndoe.test"))

        let thread = try await store.thread(id: "old-account")
        #expect(thread.messages.last?.id == sent.id)
        #expect(thread.messages.last?.from == Address(name: "John Doe", email: "jd@johndoe.test"))
    }

    @Test(arguments: [
        ("old-account", "old-account-1", nil, "old@example.org"),
        ("kite-incident", "kite-incident-1", nil, "ops@kitemail.test"),
        ("lumen-invoice", "lumen-invoice-1", "someone@example.org", "someone@example.org"),
    ])
    func refusesToReplyWithoutAnIdentity(
        threadID: String,
        messageID: String,
        override: String?,
        address: String
    ) async throws {
        let store = makeStore()
        let before = try await store.thread(id: threadID)

        await #expect(throws: MailStoreError.noIdentity(for: address)) {
            try await store.reply(reply(to: messageID, in: threadID, from: override))
        }
        #expect(try await store.thread(id: threadID) == before)
    }

    @Test
    func refusesToReplyToAMissingMessage() async {
        await #expect(throws: MailStoreError.messageNotFound("missing")) {
            try await makeStore().reply(reply(to: "missing", in: "old-account"))
        }
    }

    private func reply(
        to messageID: Message.ID,
        in threadID: MailThread.ID,
        mode: Reply.Mode = .reply,
        from: String? = nil
    ) -> Reply {
        Reply(
            threadID: threadID,
            messageID: messageID,
            mode: mode,
            fromOverride: from,
            to: [Address(email: "dana@harborpine.test")],
            body: "Thanks"
        )
    }
}
