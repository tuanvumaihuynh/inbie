import InbieMail
import Testing

@testable import InbieMailMock

struct FixtureDocumentTests {
    // Spelled in pieces so that a search of the sources for these words finds only real leaks.
    private static let bannedWords = [
        ["git", "hub"], ["ca", "mo"], ["cloud", "flare"], ["str", "ipe"], ["hug", "ging"], ["code", "rabbit"],
        ["google", "apis"], ["gs", "tatic"], ["in", "bie"], ["anti", "gravity"], ["a", "gy"], ["@g", "mail.com"],
    ].map { $0.joined() }

    @Test(arguments: FixtureDocument.allCases)
    func loads(document: FixtureDocument) {
        #expect(!document.markup.isEmpty)
    }

    @Test
    func noBodyNamesARealSource() async throws {
        let store = makeStore()
        var bodies: [String] = []
        for role in MailboxRole.allCases {
            for id in try await store.threadIDs(.mailbox(role)) {
                for message in try await store.thread(id: id).messages {
                    switch message.body {
                    case .plain(let text), .html(let text):
                        bodies.append(text.lowercased())
                    }
                }
            }
        }

        for document in FixtureDocument.allCases {
            #expect(bodies.contains(document.markup.lowercased()))
        }
        for word in Self.bannedWords {
            #expect(!bodies.contains { $0.contains(word) })
        }
    }
}
