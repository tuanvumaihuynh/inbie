extension ThreadSummary {
    public var mark: ThreadMark? {
        if hasUnread {
            return .unread
        }
        return isAnswered ? .replied : nil
    }

    /// The local part of the receiving address, as `support@`. Nil when the Space has only one
    /// route, or the address is unknown.
    public func alias(in space: Space) -> String? {
        guard space.routes.count > 1, let at = deliveredTo.lastIndex(of: "@"), at != deliveredTo.startIndex else {
            return nil
        }
        return String(deliveredTo[...at])
    }
}
