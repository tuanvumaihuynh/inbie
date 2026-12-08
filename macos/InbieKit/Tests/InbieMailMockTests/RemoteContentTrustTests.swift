import InbieMail
import Testing

/// Load Images and Always Load in the reader, and the trusted senders of Settings.
struct RemoteContentTrustTests {
    @Test
    func loadsOneMessageAndTrustsASenderOrADomain() async throws {
        let store = makeStore()
        let message = try #require(try await store.thread(id: "spam-partnership").messages.first)
        #expect(!message.allowsRemoteContent)
        #expect(!message.isFromTrustedSender)

        try await store.allowRemoteContent(inMessage: message.id)
        let allowed = try #require(try await store.thread(id: "spam-partnership").messages.first)
        #expect(allowed.allowsRemoteContent)
        #expect(!allowed.isFromTrustedSender)

        let trusted = try await store.trustSender("@" + message.from.domain.uppercased())
        #expect(trusted.sender == message.from.domain)
        #expect(try await store.thread(id: "spam-partnership").messages.first?.isFromTrustedSender == true)
        #expect(try await store.trustedSenders() == [trusted])

        try await store.removeTrustedSender(trusted.id)
        #expect(try await store.thread(id: "spam-partnership").messages.first?.isFromTrustedSender == false)
        #expect(try await store.trustedSenders().isEmpty)

        await #expect(throws: MailStoreError.self) {
            try await store.trustSender("not a sender")
        }
    }
}
