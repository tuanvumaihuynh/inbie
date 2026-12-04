public struct OutgoingMessage: Sendable, Hashable {
    public var from: String
    public var to: [Address]
    public var subject: String
    public var body: String

    public init(from: String, to: [Address], subject: String, body: String) {
        self.from = from
        self.to = to
        self.subject = subject
        self.body = body
    }
}
