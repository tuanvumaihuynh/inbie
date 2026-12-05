import InbieMail
import SwiftUI
import os

extension MailModel {
    var outboxProblems: [OutboxMessage] {
        outbox.filter { $0.problem != nil || $0.isFailed }
    }

    /// Offers to take a message back for as long as it waits to leave.
    func holdForUndo(_ send: UndoableSend) {
        undoableSends.append(send)
        AccessibilityNotification.Announcement("Sending…").post()
        Task {
            try? await Task.sleep(for: .seconds(max(send.queued.sendsAt.timeIntervalSinceNow, 0)))
            guard removeUndoableSend(send.id) else {
                return
            }
            // The outbox may already say that it did not leave.
            if !outboxProblems.contains(where: { $0.id == send.id }) {
                showToast("Sent from \(send.queued.from)")
            }
        }
    }

    func undoSend(_ id: OutboxMessage.ID) {
        guard !isTakingBackSend, let send = undoableSends.first(where: { $0.id == id }) else {
            return
        }
        removeUndoableSend(id)
        isTakingBackSend = true
        Task {
            defer {
                isTakingBackSend = false
            }
            do {
                try await store.cancelSend(id)
                reopen(send)
            } catch MailStoreError.alreadySent {
                showToast("Already sent")
            } catch {
                Self.logger.error("take back a message: \(error.localizedDescription, privacy: .public)")
                showToast(error.localizedDescription)
                // It still waits, so Undo can be tried again.
                if send.queued.sendsAt > .now {
                    undoableSends.append(send)
                }
            }
        }
    }

    func discardSend(_ id: OutboxMessage.ID) {
        Task {
            do {
                try await store.cancelSend(id)
                removeUndoableSend(id)
            } catch MailStoreError.alreadySent {
                showToast("Already sent")
            } catch {
                Self.logger.error("discard a message: \(error.localizedDescription, privacy: .public)")
                showToast(error.localizedDescription)
            }
        }
    }

    @discardableResult
    private func removeUndoableSend(_ id: OutboxMessage.ID) -> Bool {
        guard let index = undoableSends.firstIndex(where: { $0.id == id }) else {
            return false
        }
        undoableSends.remove(at: index)
        return true
    }

    private func reopen(_ send: UndoableSend) {
        switch send.draft {
        case .message(let draft):
            draft.isSending = false
            composeDraft = draft
        case .reply(let draft, let sent):
            draft.isSending = false
            // A reply started since then keeps the composer.
            if selectedThreadID == draft.threadID, replyDraft?.isUntouched != false {
                draft.resume(as: draft.mode)
                replyDraft = draft
            } else {
                composeDraft = ComposeDraft(
                    fromAddress: send.queued.from,
                    to: sent.to,
                    subject: send.queued.subject,
                    body: sent.body
                )
            }
        }
    }
}
