import Foundation
import InbieMail

struct ThreadMatcher {
    private static let snippetLength = 140

    var spaces: [Space]
    var labels: [MailLabel]
    var mailboxes: [Mailbox] = []
    /// The messages each mailbox without a role holds: a folder, or a Gmail label.
    var folderMessages: [Mailbox.ID: Set<Message.ID>] = [:]

    func messages(of thread: MailThread, in scope: MailScope) -> [Message] {
        switch scope {
        case .allInboxes:
            thread.messages.filter { $0.mailbox == .inbox }
        case .space(let id):
            isInSpace(thread, id) ? messages(of: thread, in: .allInboxes) : []
        case .flagged:
            thread.messages.filter { $0.isFlagged && $0.mailbox != .trash && $0.mailbox != .junk }
        case .mailbox(let role):
            thread.messages.filter { $0.mailbox == role }
        case .mailboxID(let id):
            messages(of: thread, inMailbox: id)
        }
    }

    /// A Space holds the threads routed to it and to the Spaces inside it.
    private func isInSpace(_ thread: MailThread, _ id: Space.ID) -> Bool {
        guard let spaceID = thread.spaceID(among: spaces) else {
            return false
        }
        return spaceID == id || spaces.first { $0.id == spaceID }?.parentID == id
    }

    private func messages(of thread: MailThread, inMailbox id: Mailbox.ID) -> [Message] {
        guard let mailbox = mailboxes.first(where: { $0.id == id }) else {
            return []
        }
        guard let role = mailbox.role else {
            let held = folderMessages[id] ?? []
            return thread.messages.filter { held.contains($0.id) }
        }
        return thread.messages.filter { message in
            guard message.accountID == mailbox.accountID else {
                return false
            }
            // Gmail's All Mail holds everything outside the trash and Spam.
            return role == .all ? message.mailbox != .trash && message.mailbox != .junk : message.mailbox == role
        }
    }

    func hasUnread(_ thread: MailThread, in scope: MailScope) -> Bool {
        messages(of: thread, in: scope).contains { !$0.isSeen }
    }

    func summary(of thread: MailThread, matching query: ThreadQuery) -> ThreadSummary? {
        let scoped = messages(of: thread, in: query.scope)
        guard let latest = scoped.last, let first = thread.messages.first else {
            return nil
        }
        let carried = thread.messages.reduce(into: Set<MailLabel.ID>()) { $0.formUnion($1.labelIDs) }
        let hasUnread = scoped.contains { !$0.isSeen }
        if let labelID = query.labelID, carried.isDisjoint(with: family(of: labelID)) {
            return nil
        }
        if query.unreadOnly && !hasUnread {
            return nil
        }
        if let text = query.searchText?.trimmingCharacters(in: .whitespacesAndNewlines), !text.isEmpty,
            !thread.messages.contains(where: { matches($0, text: text) })
        {
            return nil
        }
        return ThreadSummary(
            id: thread.id,
            spaceID: thread.spaceID(among: spaces),
            subject: first.subject,
            sender: latest.from,
            snippet: snippet(of: latest.body),
            date: latest.date,
            messageCount: thread.messages.count,
            hasUnread: hasUnread,
            isFlagged: scoped.contains(where: \.isFlagged)
                || thread.messages.contains { $0.isFlagged && $0.mailbox != .trash },
            isAnswered: thread.messages.last { $0.mailbox != .sent && $0.mailbox != .drafts }?.isAnswered ?? false,
            labelIDs: labels.map(\.id).filter(carried.contains),
            deliveredTo: latest.deliveredTo,
            accountID: latest.accountID
        )
    }

    private func family(of labelID: MailLabel.ID) -> Set<MailLabel.ID> {
        var family: Set = [labelID]
        var parents = [labelID]
        while let parent = parents.popLast() {
            for child in labels where child.parentID == parent && family.insert(child.id).inserted {
                parents.append(child.id)
            }
        }
        return family
    }

    private func matches(_ message: Message, text: String) -> Bool {
        let labelNames = labels.filter { message.labelIDs.contains($0.id) }.map(\.name)
        let fields =
            [
                message.from.name ?? "",
                message.from.email,
                message.subject,
                message.body.plainText,
                message.deliveredTo,
            ] + labelNames
        return fields.contains { $0.range(of: text, options: .caseInsensitive) != nil }
    }

    private func snippet(of body: MessageBody) -> String {
        let line = body.plainText.split(whereSeparator: \.isWhitespace).joined(separator: " ")
        return String(line.prefix(Self.snippetLength))
    }
}
