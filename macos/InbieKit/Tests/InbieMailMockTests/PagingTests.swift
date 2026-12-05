import InbieMail
import Testing

struct PagingTests {
    @Test
    func listsEverythingInOnePage() async throws {
        let page = try await makeStore().threads(matching: ThreadQuery(scope: .allInboxes), page: nil)

        #expect(page.threads.count == 25)
        #expect(page.next == nil)
    }
}
