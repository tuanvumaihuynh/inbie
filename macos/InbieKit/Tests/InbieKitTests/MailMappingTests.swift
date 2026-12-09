import Foundation
import InbieMail
import SwiftProtobuf
import Testing

@testable import InbieKit

struct MailMappingTests {
    private let received = Date(timeIntervalSince1970: 1_800_000_000)

    @Test
    func aSummaryNamesTheLastParticipant() {
        let summary = threadSummaryFromProto(
            .with {
                $0.id = "7"
                $0.subject = "Hello"
                $0.snippet = "Hi"
                $0.receivedAt = .init(date: received)
                $0.participants = [
                    .with { $0.email = "first@example.org" },
                    .with {
                        $0.email = "last@example.org"
                        $0.name = "Last"
                    },
                ]
                $0.messageCount = 3
                $0.unread = true
                $0.flagged = true
                $0.answered = true
                $0.deliveredTo = "me@example.com"
            }
        )

        #expect(
            summary
                == ThreadSummary(
                    id: "7",
                    spaceID: nil,
                    subject: "Hello",
                    sender: Address(name: "Last", email: "last@example.org"),
                    snippet: "Hi",
                    date: received,
                    messageCount: 3,
                    hasUnread: true,
                    isFlagged: true,
                    isAnswered: true,
                    labelIDs: [],
                    deliveredTo: "me@example.com"
                )
        )
    }

    @Test
    func aSummaryWithoutParticipantsHasAnEmptySender() {
        #expect(threadSummaryFromProto(.init()).sender == Address(email: ""))
    }

    @Test
    func anEmptyPageTokenEndsTheList() {
        #expect(threadPageFromProto(.init()).next == nil)
        #expect(threadPageFromProto(.with { $0.nextPageToken = "abc" }).next == ThreadPage.Token("abc"))
    }

    @Test(arguments: [
        (MailScope.allInboxes, Inbie_V1_View.OneOf_Kind.allInboxes(.init())),
        (.flagged, .flagged(.init())),
        (.mailbox(.inbox), .mailboxRole(.inbox)),
        (.mailbox(.sent), .mailboxRole(.sent)),
        (.mailbox(.drafts), .mailboxRole(.drafts)),
        (.mailbox(.archive), .mailboxRole(.archive)),
        (.mailbox(.trash), .mailboxRole(.trash)),
        (.mailbox(.all), .mailboxRole(.all)),
    ])
    func aScopeIsAView(scope: MailScope, view: Inbie_V1_View.OneOf_Kind) throws {
        let request = try #require(listThreadsRequestToProto(ThreadQuery(scope: scope), page: nil))

        #expect(request.view.kind == view)
        #expect(request.pageSize == 50)
        #expect(request.pageToken.isEmpty)
        #expect(!request.unread)
        #expect(!request.searchServer)
    }

    @Test
    func aQueryCarriesItsFiltersAndToken() throws {
        let query = ThreadQuery(scope: .allInboxes, unreadOnly: true, searchText: "seat", searchesServer: true)

        let request = try #require(listThreadsRequestToProto(query, page: ThreadPage.Token("next")))

        #expect(request.unread)
        #expect(request.query == "seat")
        #expect(request.searchServer)
        #expect(request.pageToken == "next")
    }

    @Test
    func theCoreListsNoLabel() {
        #expect(listThreadsRequestToProto(ThreadQuery(scope: .allInboxes, labelID: "people"), page: nil) == nil)
    }

    @Test(arguments: [
        (MailScope.space("work"), Inbie_V1_View.OneOf_Kind.spaceID("work")),
        (.mailboxID("12"), .mailboxID("12")),
        (.mailbox(.junk), .mailboxRole(.junk)),
    ])
    func listsASpaceAMailboxAndSpamThroughTheirView(scope: MailScope, kind: Inbie_V1_View.OneOf_Kind) throws {
        let request = try #require(listThreadsRequestToProto(ThreadQuery(scope: scope), page: nil))

        #expect(request.view.kind == kind)
    }

    @Test
    func readsAReceivedMessage() {
        let sent = received.addingTimeInterval(-60)

        let message = messageFromProto(
            .with {
                $0.id = "3"
                $0.threadID = "7"
                $0.subject = "Hello"
                $0.from = [
                    .with { $0.email = "jane@example.org" },
                    .with { $0.email = "other@example.org" },
                ]
                $0.to = [.with { $0.email = "me@example.com" }]
                $0.deliveredTo = .with { $0.email = "me@example.com" }
                $0.sentAt = .init(date: sent)
                $0.receivedAt = .init(date: received)
                $0.unread = true
                $0.flagged = true
                $0.answered = true
                $0.mailboxRole = .inbox
                $0.body = .with {
                    $0.text = "Hi"
                    $0.attachments = ["a.pdf", "logo.png"]
                }
                $0.attachments = [
                    .with {
                        $0.id = "2"
                        $0.name = "a.pdf"
                        $0.mimeType = "application/pdf"
                        $0.size = 2048
                    },
                    .with {
                        $0.id = "1.2"
                        $0.name = "logo.png"
                        $0.mimeType = "image/png"
                        $0.size = 512
                        $0.contentID = "logo@example.org"
                        $0.inline = true
                    },
                ]
                $0.accountID = "1"
                $0.cc = [.with { $0.email = "cc@example.org" }]
            }
        )

        #expect(message.id == "3")
        #expect(message.threadID == "7")
        #expect(message.from == Address(email: "jane@example.org"))
        #expect(message.to == [Address(email: "me@example.com")])
        #expect(message.deliveredTo == "me@example.com")
        #expect(message.date == sent)
        #expect(!message.isSeen)
        #expect(message.isFlagged)
        #expect(message.isAnswered)
        #expect(message.mailbox == .inbox)
        #expect(message.labelIDs.isEmpty)
        #expect(message.body == .plain("Hi"))
        #expect(
            message.attachments == [
                Attachment(id: "2", fileName: "a.pdf", byteCount: 2048, mimeType: "application/pdf"),
                Attachment(
                    id: "1.2", fileName: "logo.png", byteCount: 512, mimeType: "image/png",
                    contentID: "logo@example.org", isInline: true),
            ])
        #expect(message.accountID == "1")
        #expect(message.cc == [Address(email: "cc@example.org")])
    }

    @Test
    func aMessageYouSentIsDeliveredFromItsAddress() {
        let message = messageFromProto(
            .with {
                $0.from = [.with { $0.email = "me@example.com" }]
                $0.receivedAt = .init(date: received)
                $0.mailboxRole = .sent
            }
        )

        #expect(message.deliveredTo == "me@example.com")
        #expect(message.date == received)
        #expect(message.isSeen)
    }

    @Test
    func readsWhetherRemoteContentLoads() {
        let plain = messageFromProto(.with { $0.from = [.with { $0.email = "news@shop.example" }] })
        #expect(!plain.allowsRemoteContent)
        #expect(!plain.isFromTrustedSender)
        #expect(plain.senderTrustDomain.isEmpty)

        let trusted = messageFromProto(
            .with {
                $0.from = [.with { $0.email = "news@inspire.pinterest.com" }]
                $0.remoteContentAllowed = true
                $0.senderTrusted = true
                $0.senderTrustDomain = "pinterest.com"
            }
        )
        #expect(trusted.allowsRemoteContent)
        #expect(trusted.isFromTrustedSender)
        #expect(trusted.senderTrustDomain == "pinterest.com")
    }

    @Test(arguments: [
        (Inbie_V1_MailboxRole.inbox, false, MailboxRole.inbox),
        (.archive, false, .archive),
        (.unspecified, false, .archive),
        (.inbox, true, .trash),
        (.unspecified, true, .trash),
    ])
    func placesAMessage(role: Inbie_V1_MailboxRole, trashed: Bool, mailbox: MailboxRole) {
        let message = messageFromProto(
            .with {
                $0.mailboxRole = role
                $0.trashed = trashed
            }
        )

        #expect(message.mailbox == mailbox)
    }

    @Test
    func theHTMLPartWinsOverTheText() {
        let body = Inbie_V1_MessageBody.with {
            $0.text = "Hi"
            $0.html = "<p>Hi</p>"
        }

        #expect(messageBodyFromProto(body) == .html("<p>Hi</p>"))
    }

    @Test
    func theQuotedPartGoesUnderTheText() {
        let body = Inbie_V1_MessageBody.with {
            $0.text = "Yes"
            $0.quoted = "> Can you?"
        }

        #expect(messageBodyFromProto(body) == .plain("Yes\n\n> Can you?"))
    }

    @Test
    func readsTheUnreadCounts() {
        let counts = unreadCountsFromProto(
            .with {
                $0.allInboxes = 4
                $0.flagged = 1
                $0.mailboxes = [
                    .with {
                        $0.role = .inbox
                        $0.unread = 4
                    },
                    .with {
                        $0.role = .trash
                        $0.unread = 2
                    },
                ]
            }
        )

        #expect(counts == UnreadCounts(allInboxes: 4, flagged: 1, mailboxes: [.inbox: 4, .trash: 2]))
    }

    @Test
    func aMoveKeepsWhereEachMessageWas() {
        let move = mailboxMoveFromProto(
            .with {
                $0.messages = [
                    .with {
                        $0.messageID = "1"
                        $0.role = .inbox
                    },
                    .with { $0.messageID = "2" },
                ]
            }
        )

        #expect(move.previousMailboxes == ["1": .inbox, "2": .archive])
    }

    @Test
    func sendsANewMessage() {
        let request = sendRequestToProto(
            OutgoingMessage(
                from: "me@example.com",
                to: [Address(name: "Jane", email: "jane@example.org")],
                subject: "Hello",
                body: "Hi"
            )
        )

        #expect(request.kind == .new)
        #expect(request.messageID.isEmpty)
        #expect(request.from == "me@example.com")
        #expect(
            request.to == [
                .with {
                    $0.email = "jane@example.org"
                    $0.name = "Jane"
                }
            ])
        #expect(request.subject == "Hello")
        #expect(request.body == "Hi")
    }

    @Test(arguments: [
        (Reply.Mode.reply, Inbie_V1_SendRequest.Kind.reply),
        (.replyAll, .reply),
        (.forward, .forward),
    ])
    func sendsOnlyWhatWasTypedInAReply(mode: Reply.Mode, kind: Inbie_V1_SendRequest.Kind) {
        let reply = Reply(
            threadID: "7", messageID: "3", mode: mode, to: [Address(email: "jane@example.org")], body: "Yes")

        let request = sendRequestToProto(reply, from: "me@example.com")

        #expect(request.kind == kind)
        #expect(request.messageID == "3")
        #expect(request.from == "me@example.com")
        #expect(request.to.map(\.email) == ["jane@example.org"])
        #expect(request.subject.isEmpty)
        #expect(request.body == "Yes")
    }

    @Test
    func readsAWaitingMessage() {
        let waiting = Inbie_V1_OutboxMessage.with {
            $0.id = "9"
            $0.subject = "Hello"
            $0.sendAt = .init(date: received)
        }
        var refused = waiting
        refused.error = "mailbox unavailable"
        refused.failed = true

        #expect(
            outboxMessageFromProto(waiting, from: "me@example.com")
                == OutboxMessage(id: "9", from: "me@example.com", subject: "Hello", sendsAt: received))
        #expect(outboxMessageFromProto(refused, from: "").problem == "mailbox unavailable")
        #expect(outboxMessageFromProto(refused, from: "").isFailed)
    }

    @Test(arguments: [
        ("imap.gmail.com", "Gmail"),
        ("IMAP.googlemail.com", "Gmail"),
        ("mail.example.org", "mail.example.org"),
    ])
    func anAccountIsAnIdentity(host: String, provider: String) {
        let identity = identityFromProto(
            .with {
                $0.email = "me@example.com"
                $0.imapHost = host
            }
        )

        #expect(identity.address == "me@example.com")
        #expect(identity.provider == provider)
        #expect(identity.spaceID == nil)
    }

    @Test(arguments: [
        ("Side Projects", "side-projects"),
        ("  Help & Desk 2 ", "help-desk-2"),
        ("Café", "cafe"),
        ("***", ""),
    ])
    func makesASpaceID(name: String, id: String) {
        #expect(spaceID(fromName: name) == id)
    }

    @Test
    func readsASpaceOfTheConfig() {
        let space = spaceFromProto(
            .with {
                $0.id = "side-projects"
                $0.color = "indigo"
                $0.symbol = "star"
                $0.aliases = ["*@app.test", "me@example.com"]
            }
        )

        #expect(
            space
                == Space(
                    id: "side-projects",
                    name: "Side Projects",
                    color: .indigo,
                    symbol: "star",
                    routes: [Route(pattern: "*@app.test"), Route(pattern: "me@example.com")]
                )
        )
    }

    @Test
    func readsAndWritesWhereASpaceIs() {
        let inner = spaceFromProto(
            .with {
                $0.id = "dev"
                $0.color = "green"
                $0.parentID = "runcoil"
            })
        let top = spaceFromProto(.with { $0.id = "runcoil" })

        #expect(inner.parentID == "runcoil")
        #expect(top.parentID == nil)
        #expect(spaceToProto(inner).parentID == "runcoil")
        #expect(spaceToProto(top).parentID.isEmpty)
        let new = NewSpace(name: "Dev", color: .green, symbol: "", routes: [], parentID: "runcoil")
        #expect(spaceToProto(new, id: "dev").parentID == "runcoil")
    }

    @Test(arguments: ["blue", "purple", "pink", "red", "orange", "yellow", "green", "teal", "indigo", "gray"])
    func everyConfigColorMapsBothWays(color: String) {
        #expect(spaceColorToProto(spaceColorFromProto(color)) == color)
    }

    @Test
    func writesANewSpace() {
        let space = NewSpace(name: "Help", color: .pink, symbol: "star", routes: [Route(pattern: "me@example.com")])

        #expect(
            spaceToProto(space, id: "help")
                == .with {
                    $0.id = "help"
                    $0.color = "pink"
                    $0.symbol = "star"
                    $0.aliases = ["me@example.com"]
                }
        )
    }

    @Test
    func reloadsForChangedMailAndANewPhase() {
        var feed = ChangeFeed()
        func progress(_ phase: Inbie_V1_SyncProgress.Phase, done: Int64 = 0) -> CoreEvent {
            .syncProgress(
                .with {
                    $0.accountID = "1"
                    $0.phase = phase
                    $0.done = done
                }
            )
        }

        let events: [CoreEvent] = [
            .configLoaded(.init()),
            .threadsChanged(["7"]),
            .outboxChanged([]),
            progress(.headers),
            progress(.headers, done: 10),
            progress(.idle),
            .disconnected(reason: nil),
            progress(.idle),
        ]

        let changes = events.map { feed.isChange($0) }

        #expect(changes == [true, true, false, true, false, true, false, true])
    }
}
