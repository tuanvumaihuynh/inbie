import InbieMail

struct ThreadRowContent {
    var sender: String
    var messageCount: Int
    var trailing: String
    var subject: String
    var snippet: String
    var hasUnread: Bool
    var mark: ThreadMark?
    var alias: String?
    var isFlagged: Bool
    var chipTitle: String?
    var chipColor: LabelColor?

    init(_ summary: ThreadSummary, in scope: MailScope, spaces: [Space], labels: [MailLabel], dates: MailDateText) {
        sender = summary.sender.name ?? summary.sender.email
        messageCount = summary.messageCount
        subject = summary.subject
        snippet = summary.snippet
        hasUnread = summary.hasUnread
        mark = summary.mark
        isFlagged = summary.isFlagged

        let date = dates.short(summary.date)
        if case .space(let id) = scope {
            trailing = date
            alias = spaces.first { $0.id == id }.flatMap(summary.alias(in:))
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
