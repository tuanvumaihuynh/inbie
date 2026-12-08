import Foundation
import InbieMail
import Testing

@testable import InbieKit

private let mail = "/inbie.v1.MailService/"
private let configService = "/inbie.v1.ConfigService/"

@Suite(.timeLimit(.minutes(1)))
struct ConnectMailStoreMailboxTests {
    @Test
    func listsTheMailboxesToNest() async throws {
        let answer = Inbie_V1_ListMailboxesResponse.with {
            $0.mailboxes = [
                .with {
                    $0.id = "11"
                    $0.accountID = "1"
                    $0.name = "INBOX"
                    $0.role = .inbox
                },
                .with {
                    $0.id = "13"
                    $0.accountID = "1"
                    $0.name = "Work"
                    $0.path = "Work"
                },
                .with {
                    $0.id = "14"
                    $0.accountID = "1"
                    $0.name = "Clients"
                    $0.path = "Work/Clients"
                    $0.parentID = "13"
                },
            ]
        }

        try await withMailStore([mail + "ListMailboxes": try ok(answer)]) { _, store, _ in
            let mailboxes = try await store.mailboxes()
            let outline = MailboxNode.outline(of: mailboxes)

            #expect(mailboxes.map(\.id) == ["11", "13", "14"])
            #expect(outline.map(\.id) == ["11", "13"])
            #expect(outline.last?.children?.map(\.id) == ["14"])
        }
    }

    @Test
    func listsAMailboxThroughItsView() async throws {
        try await withMailStore([mail + "ListThreads": try ok(Inbie_V1_ListThreadsResponse())]) { server, store, _ in
            _ = try await store.threads(matching: ThreadQuery(scope: .mailboxID("14")), page: nil)

            let request: Inbie_V1_ListThreadsRequest = try sent(to: mail + "ListThreads", of: server)
            #expect(request.view.kind == .mailboxID("14"))
        }
    }

    @Test
    func listsTheAddressesMailCameTo() async throws {
        let answer = Inbie_V1_ListReceivedAddressesResponse.with {
            $0.addresses = [
                .with {
                    $0.email = "support@lumen.test"
                    $0.messageCount = 4
                    $0.spaceID = "lumen"
                }
            ]
        }

        try await withMailStore([mail + "ListReceivedAddresses": try ok(answer)]) { _, store, _ in
            let addresses = try await store.receivedAddresses()

            #expect(addresses == [ReceivedAddress(email: "support@lumen.test", messageCount: 4, spaceID: "lumen")])
        }
    }

    @Test
    func movesToAMailboxAndUndoes() async throws {
        let move = Inbie_V1_Move.with {
            $0.messages = [
                .with {
                    $0.messageID = "3"
                    $0.role = .inbox
                    $0.mailboxID = "11"
                    $0.labelID = "14"
                }
            ]
        }
        let routes = [
            mail + "Move": try ok(Inbie_V1_MoveResponse.with { $0.move = move }),
            mail + "Undo": try ok(Inbie_V1_UndoResponse()),
        ]

        try await withMailStore(routes) { server, store, _ in
            let taken = try await store.move(["7"], toMailbox: "14")
            try await store.undo(taken)

            #expect(taken.messages.map(\.labelID) == ["14"])
            let request: Inbie_V1_MoveRequest = try sent(to: mail + "Move", of: server)
            #expect(request.threadIds == ["7"])
            #expect(request.mailboxID == "14")
            let undo: Inbie_V1_UndoRequest = try sent(to: mail + "Undo", of: server)
            #expect(undo.move == move)
        }
    }

    @Test
    func aMailboxOfAnotherAccountIsRefusedInTheCoresWords() async throws {
        let routes = [mail + "Move": failure("invalid_argument", "The mailbox is of another account")]

        try await withMailStore(routes) { _, store, _ in
            await #expect(throws: MailStoreError.rejected("The mailbox is of another account")) {
                try await store.move(["7"], toMailbox: "21")
            }
        }
    }

    @Test(arguments: [true, false])
    func reportsSpamAndNotSpam(isJunk: Bool) async throws {
        let move = Inbie_V1_Move.with {
            $0.messages = [
                .with {
                    $0.messageID = "3"
                    $0.role = isJunk ? .inbox : .junk
                }
            ]
        }
        let routes = [mail + "SetJunk": try ok(Inbie_V1_SetJunkResponse.with { $0.move = move })]

        try await withMailStore(routes) { server, store, _ in
            let taken = try await store.setJunk(isJunk, for: ["7"])

            #expect(taken.previousMailboxes == ["3": isJunk ? .inbox : .junk])
            let request: Inbie_V1_SetJunkRequest = try sent(to: mail + "SetJunk", of: server)
            #expect(request.threadIds == ["7"])
            #expect(request.junk == isJunk)
        }
    }

    @Test
    func updatesASpace() async throws {
        let config = Inbie_V1_GetConfigResponse.with { $0.config.spaces = [.with { $0.id = "work" }] }
        let routes = [
            configService + "GetConfig": try ok(config),
            configService + "PutSpace": try ok(Inbie_V1_PutSpaceResponse()),
        ]
        let space = Space(
            id: "work", name: "Work", color: .purple, symbol: "briefcase",
            routes: [Route(pattern: "me@work.test"), Route(pattern: "*@work.dev")])

        try await withMailStore(routes) { server, store, _ in
            let updated = try await store.updateSpace(space)

            #expect(updated == space)
            let request: Inbie_V1_PutSpaceRequest = try sent(to: configService + "PutSpace", of: server)
            #expect(request.space.aliases == ["me@work.test", "*@work.dev"])
            #expect(request.space.color == "purple")
        }
    }

    @Test
    func neverAddsASpaceWhenUpdating() async throws {
        try await withMailStore([configService + "GetConfig": try ok(Inbie_V1_GetConfigResponse())]) {
            server, store, _ in
            await #expect(throws: MailStoreError.spaceNotFound("work")) {
                try await store.updateSpace(Space(id: "work", name: "Work", color: .blue, symbol: "", routes: []))
            }
            #expect(server.requests.count == 1)
        }
    }

    @Test
    func aRefusedSpaceKeepsTheCoresWords() async throws {
        let message = "alias *@ is not an address or *@domain"
        let routes = [
            configService + "GetConfig": try ok(Inbie_V1_GetConfigResponse()),
            configService + "PutSpace": failure("invalid_argument", message),
        ]

        try await withMailStore(routes) { _, store, _ in
            await #expect(throws: MailStoreError.rejected(message)) {
                try await store.createSpace(
                    NewSpace(name: "Work", color: .blue, symbol: "", routes: [Route(pattern: "*@")]))
            }
        }
    }

    @Test
    func deletesASpace() async throws {
        try await withMailStore([configService + "DeleteSpace": try ok(Inbie_V1_DeleteSpaceResponse())]) {
            server, store, _ in
            try await store.deleteSpace(id: "work", deletingInner: false)

            let request: Inbie_V1_DeleteSpaceRequest = try sent(to: configService + "DeleteSpace", of: server)
            #expect(request.id == "work")
            #expect(request.inner == .moveToTop)
        }
    }

    @Test
    func deletesASpaceWithTheSpacesInsideIt() async throws {
        try await withMailStore([configService + "DeleteSpace": try ok(Inbie_V1_DeleteSpaceResponse())]) {
            server, store, _ in
            try await store.deleteSpace(id: "work", deletingInner: true)

            let request: Inbie_V1_DeleteSpaceRequest = try sent(to: configService + "DeleteSpace", of: server)
            #expect(request.inner == .delete)
        }
    }

    @Test
    func repliesFromTheSpaceAddressTheMailCameTo() async throws {
        let thread = Inbie_V1_GetThreadResponse.with {
            $0.messages = [
                .with {
                    $0.id = "3"
                    $0.mailboxRole = .inbox
                    $0.deliveredTo = .with { $0.email = "Support@Lumen.test" }
                }
            ]
        }
        let accounts = Inbie_V1_ListAccountsResponse.with {
            $0.accounts = [.with { $0.email = "me@gmail.com" }]
        }
        let config = Inbie_V1_GetConfigResponse.with {
            $0.config.spaces = [
                .with {
                    $0.id = "lumen"
                    $0.aliases = ["support@lumen.test"]
                }
            ]
        }
        let routes = [
            mail + "GetThread": try ok(thread),
            "/inbie.v1.AccountService/ListAccounts": try ok(accounts),
            configService + "GetConfig": try ok(config),
            mail + "Send": try ok(Inbie_V1_SendResponse.with { $0.message = .with { $0.id = "9" } }),
        ]

        try await withMailStore(routes) { server, store, _ in
            let queued = try await store.reply(
                Reply(threadID: "7", messageID: "3", mode: .reply, to: [Address(email: "jane@example.org")], body: "Hi")
            )

            #expect(queued.from == "support@lumen.test")
            let request: Inbie_V1_SendRequest = try sent(to: mail + "Send", of: server)
            #expect(request.from == "support@lumen.test")
        }
    }
}
