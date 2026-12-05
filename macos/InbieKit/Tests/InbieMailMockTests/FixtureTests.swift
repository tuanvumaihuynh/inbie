import Foundation
import InbieMail
import Testing

struct FixtureTests {
    @Test
    func inboxKeepsTheShapeOfTheDesign() async throws {
        let store = makeStore()
        let inbox = try await store.threads(matching: ThreadQuery(scope: .allInboxes), page: nil).threads

        #expect(inbox.count == 25)
        #expect(inbox.count { $0.hasUnread } == 12)
        #expect(inbox.count { $0.isFlagged } == 2)
        #expect(inbox.count { $0.spaceID == nil } == 2)
        #expect(inbox.contains { $0.messageCount == 3 })
        #expect(inbox.contains { $0.labelIDs.count >= 2 })
        #expect(inbox.map(\.date) == inbox.map(\.date).sorted(by: >))
        #expect(inbox.allSatisfy { $0.date < referenceDate })
    }

    @Test
    func usesOnlyReservedDomains() async throws {
        let store = makeStore()
        var addresses = try await store.routeCandidates().map(\.address)
        for role in MailboxRole.allCases {
            for id in try await store.threadIDs(.mailbox(role)) {
                for message in try await store.thread(id: id).messages {
                    addresses.append(message.from.email)
                    addresses.append(contentsOf: message.to.map(\.email))
                }
            }
        }

        for address in addresses {
            let domain = try #require(address.split(separator: "@").last)
            #expect(["example.com", "example.org", "example.net"].contains(domain) || domain.hasSuffix(".test"))
        }
    }

    @Test
    func listsEveryRouteCandidateOnce() async throws {
        let candidates = try await makeStore().routeCandidates()
        let addresses = candidates.map(\.address)

        #expect(Set(addresses).count == addresses.count)
        #expect(candidates.first { $0.address == "*@lumenapp.test" }?.provider == "Cloudflare")
        #expect(candidates.first { $0.address == "billing@lumenapp.test" }?.provider == "Cloudflare")
        #expect(addresses.contains("old@example.org"))
        #expect(candidates.first { $0.address == "old@example.org" }?.provider == nil)
    }
}
