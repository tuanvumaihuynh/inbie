import Foundation
import InbieMail
import Testing

@Suite(.timeLimit(.minutes(1)))
struct ThreadPageTests {
    @Test(arguments: [
        (1, ["1", "2"], "b"),
        (2, ["1", "2"], "b"),
        // The empty page in the middle does not end the list.
        (3, ["1", "2", "3"], "d"),
        (4, ["1", "2", "3", "4"], nil),
        (9, ["1", "2", "3", "4"], nil),
    ])
    func readsPagesUntilThereAreEnough(count: Int, ids: [String], next: String?) async throws {
        let joined = try await ThreadPage.joining(until: { $0.count >= count }, page: page)

        #expect(joined.threads.map(\.id) == ids)
        #expect(joined.next?.rawValue == next)
    }

    @Test
    func goesOnFromAToken() async throws {
        let joined = try await ThreadPage.joining(from: .init("c"), until: { !$0.isEmpty }, page: page)

        #expect(joined.threads.map(\.id) == ["2", "3"])
        #expect(joined.next == .init("d"))
    }

    @Test
    func endsAtATokenThatLeadsBackToItself() async throws {
        let stuck: @Sendable (ThreadPage.Token?) async throws -> ThreadPage = { _ in
            ThreadPage(threads: [], next: .init("again"))
        }

        let joined = try await ThreadPage.joining(until: { _ in false }, page: stuck)

        #expect(joined == ThreadPage(threads: []))
    }

    /// Four pages: two threads, none, one of them again with a new one, then the last.
    private let page: @Sendable (ThreadPage.Token?) async throws -> ThreadPage = { token in
        switch token?.rawValue {
        case nil:
            ThreadPage(threads: [summary("1"), summary("2")], next: .init("b"))
        case "b":
            ThreadPage(threads: [], next: .init("c"))
        case "c":
            ThreadPage(threads: [summary("2"), summary("3")], next: .init("d"))
        default:
            ThreadPage(threads: [summary("4")])
        }
    }
}

private func summary(_ id: MailThread.ID) -> ThreadSummary {
    ThreadSummary(
        id: id,
        spaceID: nil,
        subject: "Hello",
        sender: Address(email: "jane@example.org"),
        snippet: "",
        date: Date(timeIntervalSinceReferenceDate: 0),
        messageCount: 1,
        hasUnread: false,
        isFlagged: false,
        labelIDs: [],
        deliveredTo: "me@example.com"
    )
}
