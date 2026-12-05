/// One page of the threads a query lists, newest first.
public struct ThreadPage: Sendable, Hashable {
    /// Where the next page starts, as only the store that made it understands.
    public struct Token: Sendable, Hashable {
        public var rawValue: String

        public init(_ rawValue: String) {
            self.rawValue = rawValue
        }
    }

    public var threads: [ThreadSummary]
    /// Nil after the last page.
    public var next: Token?

    public init(threads: [ThreadSummary], next: Token? = nil) {
        self.threads = threads
        self.next = next
    }
}
