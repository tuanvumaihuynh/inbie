import InbieCompose
import InbieMail
import SwiftUI
import os

extension MailModel {
    /// The identities a person can pick: a wildcard pattern is not an address to send from.
    var sendingIdentities: [Identity] {
        identities.filter { !Route(pattern: $0.address).isWildcard }
    }

    /// A new message, from the address of the Space being read, or else the first.
    func openCompose() {
        let identities = sendingIdentities
        var preferred = identities.first
        if case .space(let spaceID) = scope, let listed = identities.first(where: { $0.spaceID == spaceID }) {
            preferred = listed
        }
        showCompose(ComposeSession(store: store, from: preferred?.address ?? ""))
    }

    /// Answers the message the reader shows, in a compose window; the core adds the quote.
    func openReply(_ mode: Reply.Mode) {
        guard !isShowingSheet, let thread, thread.id == selectedThreadID, let message = thread.messageToAnswer
        else {
            return
        }
        // Answering a thread is reading it, also one the app had selected on its own.
        open(thread.id)
        let open = composeSessions.values.first { session in
            !session.isFinished && session.answer?.messageID == message.id && session.answer?.mode == mode
        }
        showCompose(open ?? ComposeSession(store: store, answering: message, mode: mode, identities: identities))
    }

    /// Opens the draft a thread holds in a compose window, when the thread is listed in Drafts or holds
    /// nothing else. Double-click and Return in the list call it.
    func editDraft(inThread id: MailThread.ID) {
        Task {
            do {
                let thread = try await store.thread(id: id)
                guard scope == .mailbox(.drafts) || thread.messageToAnswer == nil,
                    let message = thread.messages.last(where: { $0.mailbox == .drafts })
                else {
                    return
                }
                if let open = composeSessions.values.first(where: { $0.draftID == message.id }) {
                    showCompose(open)
                    return
                }
                let draft = try await store.draft(id: message.id)
                let answered = draft.answeredMessageID.flatMap { answeredID in
                    thread.messages.first { $0.id == answeredID }
                }
                showCompose(ComposeSession(store: store, draft: draft, answered: answered))
            } catch {
                Self.logger.error("open a draft: \(error.localizedDescription, privacy: .public)")
                showToast(error.localizedDescription)
            }
        }
    }

    func showCompose(_ session: ComposeSession) {
        composeSessions[session.id] = session
        guard let openComposeWindow else {
            Self.logger.error("open a compose window: no window can open one yet")
            return
        }
        openComposeWindow(id: ComposeWindow.sceneID, value: session.id)
    }

    /// Sends the message of a compose window and offers to take it back. False when it could not.
    func send(_ session: ComposeSession) async -> Bool {
        guard let queued = await session.send() else {
            announce(session.problem)
            return false
        }
        holdForUndo(UndoableSend(queued: queued, session: session))
        Task {
            await reload()
        }
        return true
    }

    /// Delete Draft in a compose window. False when the draft is still there.
    func deleteDraft(of session: ComposeSession) async -> Bool {
        guard await session.discard() else {
            announce(session.problem)
            return false
        }
        showToast("Deleted draft")
        return true
    }

    /// The compose window closed.
    func closeCompose(_ session: ComposeSession) {
        guard composeSessions.removeValue(forKey: session.id) != nil else {
            return
        }
        Task {
            switch await session.close() {
            case .keptInDrafts:
                showToast("Saved to Drafts")
            case .notSaved(let reason):
                showToast("The draft wasn’t saved. \(reason)")
            case .nothing, .discarded:
                break
            }
        }
    }

    /// The accounts' own addresses, lowercased, which the From menu lists apart from the Spaces'.
    func accountAddresses() async -> Set<String> {
        do {
            return Set(try await store.accounts().map { $0.email.lowercased() })
        } catch {
            Self.logger.error("load accounts: \(error.localizedDescription, privacy: .public)")
            return []
        }
    }

    func announce(_ problem: String?) {
        if let problem {
            AccessibilityNotification.Announcement(problem).post()
        }
    }
}
