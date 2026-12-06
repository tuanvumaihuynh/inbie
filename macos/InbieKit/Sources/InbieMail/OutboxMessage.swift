import Foundation

/// A message waiting to leave.
public struct OutboxMessage: Sendable, Hashable, Identifiable {
    public var id: String
    public var from: String
    public var subject: String
    /// When it leaves, or tries again after a problem.
    public var sendsAt: Date
    /// Why the last try failed.
    public var problem: String?
    /// The server refused it, so it is not tried again.
    public var isFailed: Bool

    public init(
        id: String,
        from: String,
        subject: String,
        sendsAt: Date,
        problem: String? = nil,
        isFailed: Bool = false
    ) {
        self.id = id
        self.from = from
        self.subject = subject
        self.sendsAt = sendsAt
        self.problem = problem
        self.isFailed = isFailed
    }
}
