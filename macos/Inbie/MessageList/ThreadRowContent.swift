import InbieMail

struct ThreadRowContent {
    var sender: String
    var messageCount: Int
    var trailing: String
    var subject: String
    var snippet: String
    var hasUnread: Bool
    var isFlagged: Bool
    var chipTitle: String?
    var chipColor: LabelColor?

    init(_ summary: ThreadSummary, in scope: MailScope, spaces: [Space], labels: [MailLabel], dates: MailDateText) {
        sender = summary.sender.name ?? summary.sender.email
        messageCount = summary.messageCount
        subject = summary.subject
        snippet = summary.snippet
        hasUnread = summary.hasUnread
        isFlagged = summary.isFlagged

        let date = dates.short(summary.date)
        if case .space = scope {
            trailing = date
        } else if let space = spaces.first(where: { $0.id == summary.spaceID }) {
            trailing = "\(space.name) · \(date)"
        } else {
            trailing = date
        }

        let chips = labels.chips(among: summary.labelIDs)
        if let first = chips.first {
            chipTitle = chips.count > 1 ? "\(first.name) +\(chips.count - 1)" : first.name
            chipColor = first.color
        }
    }
}
