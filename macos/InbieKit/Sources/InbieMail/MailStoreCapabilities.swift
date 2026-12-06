/// The parts of the domain a store can do.
public struct MailStoreCapabilities: OptionSet, Sendable, Hashable {
    public let rawValue: Int

    public init(rawValue: Int) {
        self.rawValue = rawValue
    }

    public static let labels = MailStoreCapabilities(rawValue: 1 << 0)
    /// Routing mail into Spaces and moving threads between them.
    public static let spaceMoves = MailStoreCapabilities(rawValue: 1 << 1)
}
