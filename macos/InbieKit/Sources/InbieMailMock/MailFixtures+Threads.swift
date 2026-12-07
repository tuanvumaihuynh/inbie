import Foundation
import InbieMail

extension MailFixtures {
    static func threads(now: Date) -> [MailThread] {
        recentInbox(now: now) + olderInbox(now: now) + sent(now: now) + drafts(now: now)
            + archive(now: now) + trash(now: now) + spam(now: now) + attachments(now: now)
    }

    static func thread(_ id: MailThread.ID, _ messages: [Message]) -> MailThread {
        MailThread(id: id, messages: messages)
    }
}
