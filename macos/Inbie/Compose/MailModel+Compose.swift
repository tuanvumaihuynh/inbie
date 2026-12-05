import InbieMail
import SwiftUI
import os

extension MailModel {
    /// The identities a person can pick: a wildcard pattern is not an address to send from.
    var sendingIdentities: [Identity] {
        identities.filter { !Route(pattern: $0.address).isWildcard }
    }

    func openReply(_ mode: Reply.Mode) {
        guard !isShowingSheet, let thread, thread.id == selectedThreadID, let message = thread.messageToAnswer
        else {
            return
        }
        // Answering a thread is reading it, also one the app had selected on its own.
        open(thread.id)
        if let replyDraft {
            replyDraft.resume(as: mode)
        } else {
            replyDraft = ReplyDraft(answering: message, mode: mode, identities: identities)
        }
    }

    func closeReply() {
        replyDraft = nil
        listFocusRequests += 1
    }

    func sendReply() {
        guard let draft = replyDraft, !draft.isSending, let reply = draft.outgoing else {
            return
        }
        draft.isSending = true
        enqueue { [self] in
            do {
                let queued = try await store.reply(reply)
                if replyDraft === draft {
                    closeReply()
                }
                holdForUndo(UndoableSend(queued: queued, draft: .reply(draft, sent: reply)))
            } catch MailStoreError.noIdentity(let address) {
                draft.problem =
                    address.isEmpty
                    ? "The address this mail came to is unknown. Unlock From to choose one."
                    : "No sending address matches \(address). Unlock From to choose one."
                announce(draft.problem)
            } catch {
                Self.logger.error("send a reply: \(error.localizedDescription, privacy: .public)")
                draft.problem = error.localizedDescription
                announce(draft.problem)
            }
            draft.isSending = false
            await reload()
        }
    }

    func openCompose() {
        guard !isShowingSheet else {
            return
        }
        let identities = sendingIdentities
        var preferred = identities.first
        if case .space(let spaceID) = scope, let listed = identities.first(where: { $0.spaceID == spaceID }) {
            preferred = listed
        }
        composeDraft = ComposeDraft(fromAddress: preferred?.address ?? "")
    }

    func sendComposedMessage() {
        guard let draft = composeDraft, !draft.isSending, let message = draft.outgoing else {
            return
        }
        draft.isSending = true
        enqueue { [self] in
            do {
                let queued = try await store.send(message)
                if composeDraft === draft {
                    composeDraft = nil
                }
                holdForUndo(UndoableSend(queued: queued, draft: .message(draft)))
            } catch {
                Self.logger.error("send a message: \(error.localizedDescription, privacy: .public)")
                draft.problem = error.localizedDescription
                announce(draft.problem)
            }
            draft.isSending = false
            await reload()
        }
    }

    func announce(_ problem: String?) {
        if let problem {
            AccessibilityNotification.Announcement(problem).post()
        }
    }
}
