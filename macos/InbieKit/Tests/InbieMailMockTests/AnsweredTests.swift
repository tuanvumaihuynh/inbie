import InbieMail
import Testing

struct AnsweredTests {
    @Test(arguments: [MailScope.allInboxes, .space("personal")])
    func everyRowStateAppears(scope: MailScope) async throws {
        let rows = try await makeStore().threads(matching: ThreadQuery(scope: scope), page: nil).threads

        #expect(rows.contains { $0.hasUnread })
        #expect(rows.contains { !$0.hasUnread && $0.isAnswered })
        #expect(rows.contains { !$0.hasUnread && !$0.isAnswered })
    }

    @Test(arguments: [(Reply.Mode.reply, true), (.replyAll, true), (.forward, false)])
    func aReplyMarksTheMessageItAnswers(mode: Reply.Mode, marks: Bool) async throws {
        let store = makeStore()
        #expect(try await store.summary("lumen-invoice")?.isAnswered == false)

        _ = try await store.reply(reply(to: "lumen-invoice-1", in: "lumen-invoice", mode: mode))

        #expect(try await store.thread(id: "lumen-invoice").messages.first?.isAnswered == marks)
        #expect(try await store.summary("lumen-invoice")?.isAnswered == marks)
    }

    @Test
    func aThreadFollowsItsNewestReceivedMessage() async throws {
        let store = makeStore()
        // An earlier message of the thread was answered, the newest one was not.
        #expect(try await store.thread(id: "lumen-license").messages.first?.isAnswered == true)
        #expect(try await store.summary("lumen-license")?.isAnswered == false)

        _ = try await store.reply(reply(to: "lumen-license-1", in: "lumen-license", mode: .reply))
        #expect(try await store.summary("lumen-license")?.isAnswered == false)

        _ = try await store.reply(reply(to: "lumen-license-3", in: "lumen-license", mode: .reply))
        #expect(try await store.summary("lumen-license")?.isAnswered == true)
    }

    private func reply(to messageID: Message.ID, in threadID: MailThread.ID, mode: Reply.Mode) -> Reply {
        Reply(
            threadID: threadID,
            messageID: messageID,
            mode: mode,
            to: [Address(email: "dana@harborpine.test")],
            body: "Thanks"
        )
    }
}
