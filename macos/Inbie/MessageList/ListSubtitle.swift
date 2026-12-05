import InbieMail

enum ListSubtitle {
    /// While there are more rows to load, the counts are only of those loaded.
    static func text(for rows: [ThreadSummary], hasMore: Bool) -> String {
        let more = hasMore ? "+" : ""
        let total = rows.count == 1 && !hasMore ? "1 message" : "\(rows.count)\(more) messages"
        let unread = rows.count(where: \.hasUnread)
        return unread == 0 ? total : "\(total) · \(unread)\(more) unread"
    }
}
