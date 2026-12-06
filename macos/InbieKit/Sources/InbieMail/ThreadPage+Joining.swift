extension ThreadPage {
    /// The pages from `start` as one, read until `isEnough` holds for the threads so far or the last
    /// page was read. A thread that two pages list comes once.
    public static func joining(
        from start: Token? = nil,
        until isEnough: @Sendable ([ThreadSummary]) -> Bool,
        page: @Sendable (Token?) async throws -> ThreadPage
    ) async throws -> ThreadPage {
        var threads: [ThreadSummary] = []
        var listed: Set<MailThread.ID> = []
        var token = start
        repeat {
            let read = try await page(token)
            threads += read.threads.filter { listed.insert($0.id).inserted }
            // A token that leads back to itself would never end.
            token = read.next == token ? nil : read.next
        } while token != nil && !isEnough(threads)
        return ThreadPage(threads: threads, next: token)
    }
}
