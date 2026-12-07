import Foundation
import InbieMail

extension MockMailStore {
    public func saveDraft(_ content: DraftContent) throws -> Draft {
        if let id = content.draftID, storedDrafts[id] == nil {
            throw MailStoreError.draftNotFound(id)
        }
        let identity = try Identity.sending(as: content.from, among: storedIdentities)
        let id = content.draftID ?? UUID().uuidString
        let draft = Draft(
            id: id,
            accountID: MailFixtures.accountID(receivingAt: content.from),
            kind: content.kind,
            answeredMessageID: content.answeredMessageID,
            from: content.from,
            to: content.to,
            cc: content.cc,
            bcc: content.bcc,
            subject: content.subject,
            body: content.body,
            attachments: try attachments(content.attachments, of: id),
            savedAt: currentDate
        )
        let answeredThreadID = content.answeredMessageID.flatMap { answeredID in
            storedThreads.values.first { $0.messages.contains { $0.id == answeredID } }?.id
        }
        let threadID = removeDraftMessage(id) ?? answeredThreadID ?? "draft-\(id)"
        var thread = storedThreads[threadID] ?? MailThread(id: threadID, messages: [])
        thread.messages.append(
            Message(
                id: id,
                threadID: threadID,
                from: Address(name: identity.name, email: content.from),
                to: content.to,
                cc: content.cc,
                deliveredTo: content.from,
                subject: content.subject,
                date: currentDate,
                isSeen: true,
                mailbox: .drafts,
                body: .plain(content.body),
                attachments: draft.attachments,
                accountID: draft.accountID
            )
        )
        storedThreads[threadID] = thread
        storedDrafts[id] = draft
        changeBroadcaster.send(())
        return draft
    }

    public func draft(id: Draft.ID) throws -> Draft {
        guard let draft = storedDrafts[id] else {
            throw MailStoreError.draftNotFound(id)
        }
        return draft
    }

    public func deleteDraft(id: Draft.ID) throws {
        guard storedDrafts.removeValue(forKey: id) != nil else {
            throw MailStoreError.draftNotFound(id)
        }
        _ = removeDraftMessage(id)
        changeBroadcaster.send(())
    }

    /// Takes the draft's message out of its thread, and returns the thread's ID.
    private func removeDraftMessage(_ id: Draft.ID) -> MailThread.ID? {
        guard var thread = storedThreads.values.first(where: { $0.messages.contains { $0.id == id } }) else {
            return nil
        }
        thread.messages.removeAll { $0.id == id }
        storedThreads[thread.id] = thread.messages.isEmpty ? nil : thread
        return thread.id
    }
}
