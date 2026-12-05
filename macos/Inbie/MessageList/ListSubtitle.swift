import InbieMail

enum ListSubtitle {
    static func text(for rows: [ThreadSummary]) -> String {
        let total = rows.count == 1 ? "1 message" : "\(rows.count) messages"
        let unread = rows.count(where: \.hasUnread)
        return unread == 0 ? total : "\(total) · \(unread) unread"
    }
}
