import InbieMail

enum ListSubtitle {
    /// While there are more rows to load, the counts are only of those loaded.
    /// A folder's list names its account after the counts.
    static func text(for rows: [ThreadSummary], hasMore: Bool, account: String? = nil) -> String {
        let more = hasMore ? "+" : ""
        let total = rows.count == 1 && !hasMore ? "1 message" : "\(rows.count)\(more) messages"
        let unread = rows.count(where: \.hasUnread)
        let counts = unread == 0 ? total : "\(total) · \(unread)\(more) unread"
        return account.map { "\(counts) · \($0)" } ?? counts
    }
}
