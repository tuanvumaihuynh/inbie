import Foundation
import Testing

@testable import InbieMail

struct ThreadRowMarkTests {
    @Test(arguments: [
        (true, false, ThreadMark.unread),
        (true, true, ThreadMark.unread),
        (false, true, ThreadMark.replied),
        (false, false, nil),
    ])
    func marksARowOnce(hasUnread: Bool, isAnswered: Bool, expected: ThreadMark?) {
        let thread = summary(hasUnread: hasUnread, isAnswered: isAnswered)

        #expect(thread.mark == expected)
    }

    @Test(arguments: [
        ("support@lumen.test", "support@"),
        ("a@b@lumen.test", "a@b@"),
        ("", nil),
        ("support", nil),
        ("@lumen.test", nil),
    ])
    func namesTheAliasInASpaceWithSeveralRoutes(deliveredTo: String, expected: String?) {
        let space = space(routes: ["support@lumen.test", "billing@lumen.test"])

        #expect(summary(deliveredTo: deliveredTo).alias(in: space) == expected)
    }

    @Test func namesTheAliasInASpaceWithAWildcardRoute() {
        let space = space(routes: ["*@lumen.test"])

        #expect(summary(deliveredTo: "support@lumen.test").alias(in: space) == "support@")
    }

    @Test(arguments: [[], ["support@lumen.test"]])
    func namesNoAliasInASpaceWithOneAddressOrNone(routes: [String]) {
        #expect(summary(deliveredTo: "support@lumen.test").alias(in: space(routes: routes)) == nil)
    }

    private func space(routes: [String]) -> Space {
        Space(
            id: "lumen", name: "Lumen", color: .orange, symbol: "app.badge", routes: routes.map { Route(pattern: $0) })
    }

    private func summary(hasUnread: Bool = false, isAnswered: Bool = false, deliveredTo: String = "") -> ThreadSummary {
        ThreadSummary(
            id: "1",
            spaceID: nil,
            subject: "Hello",
            sender: Address(email: "jane@example.org"),
            snippet: "",
            date: .distantPast,
            messageCount: 1,
            hasUnread: hasUnread,
            isFlagged: false,
            isAnswered: isAnswered,
            labelIDs: [],
            deliveredTo: deliveredTo
        )
    }
}
