import Foundation
import InbieMail
import SwiftProtobuf
import Testing

@testable import InbieKit

struct MailboxMappingTests {
    @Test
    func readsAMailbox() {
        let nested = mailboxFromProto(
            .with {
                $0.id = "14"
                $0.accountID = "1"
                $0.name = "Clients"
                $0.path = "Work/Clients"
                $0.parentID = "13"
                $0.unreadCount = 2
                $0.totalCount = 9
            })
        let spam = mailboxFromProto(
            .with {
                $0.id = "5"
                $0.accountID = "1"
                $0.name = "Spam"
                $0.path = "[Gmail]/Spam"
                $0.role = .junk
            })

        #expect(
            nested
                == Mailbox(
                    id: "14", accountID: "1", name: "Clients", path: "Work/Clients", parentID: "13", unreadCount: 2,
                    totalCount: 9))
        #expect(spam.parentID == nil)
        #expect(spam.role == .junk)
        #expect(MailboxRole.junk.displayName == "Spam")
    }

    @Test(arguments: MailboxRole.allCases)
    func keepsEveryRole(role: MailboxRole) {
        #expect(mailboxRoleFromProto(mailboxRoleToProto(role)) == role)
    }

    @Test
    func readsAMoveAndHandsItBackAsItCame() {
        let move = Inbie_V1_Move.with {
            $0.messages = [
                .with {
                    $0.messageID = "3"
                    $0.role = .inbox
                    $0.mailboxID = "11"
                    $0.labelID = "14"
                },
                .with {
                    $0.messageID = "4"
                    $0.mailboxID = "20"
                },
            ]
        }

        let read = mailboxMoveFromProto(move)

        #expect(
            read.messages == [
                MailboxMove.MovedMessage(messageID: "3", role: .inbox, mailboxID: "11", labelID: "14"),
                MailboxMove.MovedMessage(messageID: "4", role: nil, mailboxID: "20"),
            ])
        #expect(read.previousMailboxes == ["3": .inbox, "4": .archive])
        #expect(mailboxMoveToProto(read) == move)
    }

    @Test
    func readsAReceivedAddress() {
        let received = Date(timeIntervalSince1970: 1_800_000_000)

        let owned = receivedAddressFromProto(
            .with {
                $0.email = "support@lumen.test"
                $0.messageCount = 12
                $0.lastReceivedAt = .init(date: received)
                $0.spaceID = "lumen"
            })
        let free = receivedAddressFromProto(.with { $0.email = "new@lumen.test" })

        #expect(
            owned
                == ReceivedAddress(
                    email: "support@lumen.test", messageCount: 12, lastReceivedAt: received, spaceID: "lumen"))
        #expect(free.lastReceivedAt == nil)
        #expect(free.spaceID == nil)
    }

    @Test
    func countsSpamAndEachSpace() {
        let counts = unreadCountsFromProto(
            .with {
                $0.allInboxes = 4
                $0.mailboxes = [
                    .with {
                        $0.role = .junk
                        $0.unread = 2
                    }
                ]
                $0.spaces = [
                    .with {
                        $0.spaceID = "work"
                        $0.unread = 3
                    }
                ]
            })

        #expect(counts == UnreadCounts(allInboxes: 4, spaces: ["work": 3], mailboxes: [.junk: 2]))
    }

    @Test
    func aMessageInSpamIsInSpam() {
        let message = messageFromProto(
            .with {
                $0.id = "3"
                $0.mailboxRole = .inbox
                $0.junk = true
            })

        #expect(message.mailbox == .junk)
    }

    @Test
    func writesASpaceAsItIs() {
        let space = Space(
            id: "lumen", name: "Lumen", color: .orange, symbol: "app",
            routes: [Route(pattern: "support@lumen.test"), Route(pattern: "*@lumen.dev")])

        let written = spaceToProto(space)

        #expect(written.id == "lumen")
        #expect(written.color == "orange")
        #expect(written.symbol == "app")
        #expect(written.aliases == ["support@lumen.test", "*@lumen.dev"])
    }

    @Test
    func readsTheAccountOfARow() {
        #expect(threadSummaryFromProto(.with { $0.accountID = "2" }).accountID == "2")
        #expect(threadSummaryFromProto(.with { $0.id = "7" }).accountID == nil)
    }
}
