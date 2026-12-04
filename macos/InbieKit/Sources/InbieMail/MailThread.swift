import Foundation

public struct MailThread: Sendable, Hashable, Identifiable {
    public var id: String
    public var spaceOverride: Space.ID?
    public var messages: [Message] {
        didSet { messages = Self.sortedByDate(messages) }
    }

    public init(id: String, spaceOverride: Space.ID? = nil, messages: [Message]) {
        self.id = id
        self.spaceOverride = spaceOverride
        self.messages = Self.sortedByDate(messages)
    }

    public func spaceID(among spaces: [Space]) -> Space.ID? {
        if let spaceOverride {
            return spaceOverride
        }
        let received = messages.last { $0.mailbox != .sent && $0.mailbox != .drafts }
        guard let message = received ?? messages.last else {
            return nil
        }
        return Space.receiving(message.deliveredTo, among: spaces)?.id
    }

    private static func sortedByDate(_ messages: [Message]) -> [Message] {
        messages.sorted { ($0.date, $0.id) < ($1.date, $1.id) }
    }
}
