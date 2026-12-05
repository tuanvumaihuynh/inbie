import Connect
import Foundation
import InbieMail
import SwiftProtobuf
import Testing

@testable import InbieKit

private let mail = "/inbie.v1.MailService/"
private let configService = "/inbie.v1.ConfigService/"
private let listAccounts = "/inbie.v1.AccountService/ListAccounts"

@Suite(.timeLimit(.minutes(1)))
struct ConnectMailStoreTests {
    @Test
    func listsAPageOfThreads() async throws {
        let answer = Inbie_V1_ListThreadsResponse.with {
            $0.threads = [.with { $0.id = "7" }]
            $0.nextPageToken = "more"
        }

        try await withStore([mail + "ListThreads": try ok(answer)]) { server, store in
            let page = try await store.threads(
                matching: ThreadQuery(scope: .flagged), page: ThreadPage.Token("token"))

            #expect(page.threads.map(\.id) == ["7"])
            #expect(page.next == ThreadPage.Token("more"))
            let request: Inbie_V1_ListThreadsRequest = try sent(to: mail + "ListThreads", of: server)
            #expect(request.view.kind == .flagged(.init()))
            #expect(request.pageToken == "token")
        }
    }

    @Test
    func listsASpaceWithoutACall() async throws {
        try await withStore([:]) { server, store in
            let page = try await store.threads(matching: ThreadQuery(scope: .space("work")), page: nil)

            #expect(page == ThreadPage(threads: []))
            #expect(server.requests.isEmpty)
        }
    }

    @Test
    func readsAThread() async throws {
        let answer = Inbie_V1_GetThreadResponse.with { $0.messages = [.with { $0.id = "3" }] }

        try await withStore([mail + "GetThread": try ok(answer)]) { server, store in
            let thread = try await store.thread(id: "7")

            #expect(thread.id == "7")
            #expect(thread.messages.map(\.id) == ["3"])
            let request: Inbie_V1_GetThreadRequest = try sent(to: mail + "GetThread", of: server)
            #expect(request.id == "7")
        }
    }

    @Test
    func aThreadTheCoreDoesNotKnowIsMissing() async throws {
        try await withStore([mail + "GetThread": failure("not_found", "no thread")]) { _, store in
            await #expect(throws: MailStoreError.threadNotFound("7")) {
                try await store.thread(id: "7")
            }
        }
    }

    @Test
    func readsTheCounts() async throws {
        let answer = Inbie_V1_GetUnreadCountsResponse.with { $0.allInboxes = 5 }

        try await withStore([mail + "GetUnreadCounts": try ok(answer)]) { _, store in
            let counts = try await store.unreadCounts()

            #expect(counts == UnreadCounts(allInboxes: 5))
        }
    }

    @Test
    func setsSeenAndFlagged() async throws {
        let routes = [
            mail + "SetSeen": try ok(Inbie_V1_SetSeenResponse()),
            mail + "SetFlagged": try ok(Inbie_V1_SetFlaggedResponse()),
        ]

        try await withStore(routes) { server, store in
            try await store.setSeen(true, for: ["1", "2"])
            try await store.setFlagged(true, for: ["3"])

            let seen: Inbie_V1_SetSeenRequest = try sent(to: mail + "SetSeen", of: server)
            #expect(seen.threadIds == ["1", "2"])
            #expect(seen.seen)
            let flagged: Inbie_V1_SetFlaggedRequest = try sent(to: mail + "SetFlagged", of: server)
            #expect(flagged.threadIds == ["3"])
            #expect(flagged.flagged)
        }
    }

    @Test(arguments: ["Archive", "Delete"])
    func handsAMoveBackAsItCame(call: String) async throws {
        let move = Inbie_V1_Move.with {
            $0.messages = [
                .with {
                    $0.messageID = "3"
                    $0.role = .inbox
                    $0.mailboxID = "12"
                }
            ]
        }
        // Both answers hold the move in the same field.
        let routes = [
            mail + call: try ok(Inbie_V1_ArchiveResponse.with { $0.move = move }),
            mail + "Undo": try ok(Inbie_V1_UndoResponse()),
        ]

        try await withStore(routes) { server, store in
            let taken =
                call == "Archive" ? try await store.archive(["7"]) : try await store.delete(["7"])
            #expect(taken.previousMailboxes == ["3": .inbox])

            try await store.undo(taken)

            let request: Inbie_V1_ArchiveRequest = try sent(to: mail + call, of: server)
            #expect(request.threadIds == ["7"])
            let undo: Inbie_V1_UndoRequest = try sent(to: mail + "Undo", of: server)
            #expect(undo.move == move)
            await #expect(throws: MailStoreError.moveNotFound) {
                try await store.undo(taken)
            }
        }
    }

    @Test
    func sendsANewMessage() async throws {
        let answer = Inbie_V1_SendResponse.with { $0.message = .with { $0.id = "9" } }

        try await withStore([mail + "Send": try ok(answer)]) { server, store in
            let queued = try await store.send(
                OutgoingMessage(
                    from: "me@example.com", to: [Address(email: "jane@example.org")], subject: "Hello", body: "Hi"))

            #expect(queued.id == "9")
            #expect(queued.from == "me@example.com")
            let request: Inbie_V1_SendRequest = try sent(to: mail + "Send", of: server)
            #expect(request.kind == .new)
        }
    }

    @Test
    func repliesFromTheAddressTheMailCameTo() async throws {
        let thread = Inbie_V1_GetThreadResponse.with {
            $0.messages = [
                .with {
                    $0.id = "3"
                    $0.mailboxRole = .inbox
                    $0.deliveredTo = .with { $0.email = "Me@Example.com" }
                }
            ]
        }
        let routes = [
            mail + "GetThread": try ok(thread),
            listAccounts: try ok(accounts()),
            mail + "Send": try ok(Inbie_V1_SendResponse.with { $0.message = .with { $0.id = "9" } }),
        ]

        try await withStore(routes) { server, store in
            let queued = try await store.reply(reply())

            #expect(queued.from == "me@example.com")
            let request: Inbie_V1_SendRequest = try sent(to: mail + "Send", of: server)
            #expect(request.kind == .reply)
            #expect(request.messageID == "3")
            #expect(request.from == "me@example.com")
        }
    }

    @Test
    func aReplyWithAChosenFromAsksNothingFirst() async throws {
        let answer = Inbie_V1_SendResponse.with { $0.message = .with { $0.id = "9" } }

        try await withStore([mail + "Send": try ok(answer)]) { server, store in
            _ = try await store.reply(reply(mode: .forward, from: "other@example.com"))

            #expect(server.requests.map(\.uri) == [mail + "Send"])
            let request: Inbie_V1_SendRequest = try sent(to: mail + "Send", of: server)
            #expect(request.kind == .forward)
            #expect(request.from == "other@example.com")
        }
    }

    @Test
    func aRefusalCarriesTheCoresMessage() async throws {
        let refusal = failure("failed_precondition", "Sending from aliases comes with Spaces")

        try await withStore([mail + "Send": refusal]) { _, store in
            let error = await #expect(throws: ConnectError.self) {
                try await store.reply(reply(from: "alias@example.com"))
            }

            #expect(error?.localizedDescription == "Sending from aliases comes with Spaces")
        }
    }

    @Test
    func cancelsASend() async throws {
        try await withStore([mail + "CancelSend": try ok(Inbie_V1_CancelSendResponse())]) { server, store in
            try await store.cancelSend("9")

            let request: Inbie_V1_CancelSendRequest = try sent(to: mail + "CancelSend", of: server)
            #expect(request.id == "9")
        }
    }

    @Test(arguments: ["failed_precondition", "not_found"])
    func aMessageThatLeftCannotBeCancelled(code: String) async throws {
        try await withStore([mail + "CancelSend": failure(code, "gone")]) { _, store in
            await #expect(throws: MailStoreError.alreadySent) {
                try await store.cancelSend("9")
            }
        }
    }

    @Test
    func readsTheAccountsAsIdentities() async throws {
        try await withStore([listAccounts: try ok(accounts())]) { _, store in
            let identities = try await store.identities()
            let candidates = try await store.routeCandidates()

            #expect(identities.map(\.address) == ["me@example.com"])
            #expect(candidates == [RouteCandidate(address: "me@example.com", provider: "Gmail")])
        }
    }

    @Test
    func readsTheSpacesOfTheConfig() async throws {
        let answer = Inbie_V1_GetConfigResponse.with {
            $0.config.spaces = [.with { $0.id = "side-projects" }]
        }

        try await withStore([configService + "GetConfig": try ok(answer)]) { _, store in
            let spaces = try await store.spaces()

            #expect(spaces.map(\.name) == ["Side Projects"])
        }
    }

    @Test
    func createsASpaceUnderAnIDFromItsName() async throws {
        let routes = [
            configService + "GetConfig": try ok(Inbie_V1_GetConfigResponse()),
            configService + "PutSpace": try ok(Inbie_V1_PutSpaceResponse()),
        ]

        try await withStore(routes) { server, store in
            let space = try await store.createSpace(
                NewSpace(name: "Side Projects", color: .blue, symbol: "star", routes: []))

            #expect(space.id == "side-projects")
            #expect(space.name == "Side Projects")
            let request: Inbie_V1_PutSpaceRequest = try sent(to: configService + "PutSpace", of: server)
            #expect(request.space.id == "side-projects")
            #expect(request.space.color == "blue")
        }
    }

    @Test
    func neverReplacesASpace() async throws {
        let answer = Inbie_V1_GetConfigResponse.with { $0.config.spaces = [.with { $0.id = "work" }] }

        try await withStore([configService + "GetConfig": try ok(answer)]) { server, store in
            await #expect(throws: MailStoreError.spaceExists(name: "Work")) {
                try await store.createSpace(NewSpace(name: "Work", color: .blue, symbol: "star", routes: []))
            }
            #expect(server.requests.count == 1)
        }
    }

    @Test
    func leavesOutWhatTheCoreCannotDo() async throws {
        try await withStore([:]) { server, store in
            #expect(store.capabilities.isEmpty)
            let labels = await store.labels()
            #expect(labels.isEmpty)
            await #expect(throws: MailStoreError.notSupported) {
                try await store.move(["7"], toSpace: nil)
            }
            await #expect(throws: MailStoreError.notSupported) {
                try await store.updateLabels(of: ["7"], adding: [], removing: [])
            }
            await #expect(throws: MailStoreError.notSupported) {
                try await store.addSenderRule(labelID: "people", sender: "jane@example.org")
            }
            #expect(server.requests.isEmpty)
        }
    }

    @Test
    func tellsAboutChangedThreads() async throws {
        let event = Inbie_V1_StreamEventsResponse.with { $0.threadsChanged = .with { $0.threadIds = ["7"] } }

        try await withStore(["/inbie.v1.EventService/StreamEvents": try stream(event)]) { _, store in
            var changes = store.changes().makeAsyncIterator()

            #expect(await changes.next(isolation: #isolation) != nil)
        }
    }

    @Test
    func namesTheAccountOfAWaitingMessage() async throws {
        let event = Inbie_V1_StreamEventsResponse.with {
            $0.outboxChanged = .with {
                $0.messages = [
                    .with {
                        $0.id = "9"
                        $0.accountID = "1"
                    }
                ]
            }
        }
        let routes = [
            "/inbie.v1.EventService/StreamEvents": try stream(event),
            listAccounts: try ok(accounts()),
        ]

        try await withStore(routes) { _, store in
            var outbox = store.outbox().makeAsyncIterator()

            let messages = await outbox.next(isolation: #isolation)

            #expect(messages?.map(\.id) == ["9"])
            #expect(messages?.map(\.from) == ["me@example.com"])
        }
    }

    private func accounts() -> Inbie_V1_ListAccountsResponse {
        .with {
            $0.accounts = [
                .with {
                    $0.id = "1"
                    $0.email = "me@example.com"
                    $0.imapHost = "imap.gmail.com"
                }
            ]
        }
    }

    private func reply(mode: Reply.Mode = .reply, from: String? = nil) -> Reply {
        Reply(
            threadID: "7",
            messageID: "3",
            mode: mode,
            fromOverride: from,
            to: [Address(email: "jane@example.org")],
            body: "Yes"
        )
    }

    private func ok(_ message: some SwiftProtobuf.Message) throws -> StubServer.Response {
        .init(contentType: "application/proto", chunks: [try message.serializedData()])
    }

    private func failure(_ code: String, _ message: String) -> StubServer.Response {
        .init(
            status: .badRequest,
            contentType: "application/json",
            chunks: [Data(#"{"code":"\#(code)","message":"\#(message)"}"#.utf8)]
        )
    }

    private func stream(_ event: Inbie_V1_StreamEventsResponse) throws -> StubServer.Response {
        .init(
            contentType: "application/connect+proto",
            chunks: [envelope(try event.serializedData()), envelope(Data("{}".utf8), flags: 0b10)]
        )
    }

    private func sent<Request: SwiftProtobuf.Message>(to path: String, of server: StubServer) throws -> Request {
        let request = try #require(server.requests.first { $0.uri == path })
        return try Request(serializedBytes: request.body)
    }

    /// Runs `body` against a store whose core answers `routes`, and stops the server also when
    /// `body` throws.
    private func withStore(
        _ routes: [String: StubServer.Response],
        _ body: (StubServer, ConnectMailStore) async throws -> Void
    ) async throws {
        let directory = try ShortDirectory()
        defer { directory.remove() }
        let socketPath = directory.path("stub.sock")
        let unknown = StubServer.Response(status: .notFound, contentType: "text/plain", chunks: [])
        let server = try await StubServer(socketPath: socketPath, response: unknown, routes: routes)

        do {
            try await body(server, ConnectMailStore(client: CoreClient(socketPath: socketPath)))
        } catch {
            try? await server.stop()
            throw error
        }
        try await server.stop()
    }
}
