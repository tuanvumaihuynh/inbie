import Foundation
import InbieMail

extension MailModel {
    /// Each account's folders and labels, as the sidebar lists them.
    var accountFolders: [AccountFolders] {
        AccountFolders.sections(of: accounts, mailboxes: mailboxes)
    }

    /// Drafts shows how many there are; the other rows how many are unread.
    func sidebarCount(of scope: MailScope) -> Int {
        guard scope == .mailbox(.drafts) else {
            return unreadCounts.count(in: scope)
        }
        return mailboxes.filter { $0.role == .drafts }.reduce(0) { $0 + $1.totalCount }
    }

    func mailbox(id: Mailbox.ID) -> Mailbox? {
        mailboxes.first { $0.id == id }
    }

    func account(id: Account.ID?) -> Account? {
        accounts.first { $0.id == id }
    }

    /// The list's title: a folder's name, or the scope's.
    var listTitle: String {
        if case .mailboxID(let id) = scope {
            return mailbox(id: id).map { $0.role?.displayName ?? $0.name } ?? ""
        }
        return scope.title(among: spaces)
    }

    /// A folder's account, which the list's subtitle names after the counts.
    var listAccount: Account? {
        guard case .mailboxID(let id) = scope else {
            return nil
        }
        return account(id: mailbox(id: id)?.accountID)
    }

    func moveTargets(forAccount accountID: Account.ID?) -> [MoveTarget] {
        MoveTarget.targets(forAccount: accountID, among: mailboxes)
    }

    /// Sent mail and drafts stay where they are: Spam and Move to… leave them.
    var listsWrittenMail: Bool {
        switch listedView.scope {
        case .mailbox(.sent), .mailbox(.drafts):
            true
        case .mailboxID(let id):
            [.sent, .drafts].contains(mailbox(id: id)?.role)
        default:
            false
        }
    }

    /// The Spam list says so for each row; elsewhere only a loaded thread can.
    func isInSpam(_ id: MailThread.ID) -> Bool {
        switch listedView.scope {
        case .mailbox(.junk):
            return true
        case .mailboxID(let mailboxID) where mailbox(id: mailboxID)?.role == .junk:
            return true
        default:
            guard let thread, thread.id == id else {
                return false
            }
            return thread.latestReceived?.mailbox == .junk
        }
    }

    /// The mailbox of the account that the listed scope stands for; nil for Flagged.
    func currentMailboxID(ofAccount accountID: Account.ID?) -> Mailbox.ID? {
        let role: MailboxRole
        switch listedView.scope {
        case .mailboxID(let id):
            return id
        case .allInboxes, .space:
            role = .inbox
        case .mailbox(let listed):
            role = listed
        case .flagged:
            return nil
        }
        return mailboxes.first { $0.accountID == accountID && $0.role == role }?.id
    }

    /// The account's own folders and the threads dragged from the list.
    func canDrop(on mailbox: Mailbox) -> Bool {
        guard let dragged = draggedThread, !listsWrittenMail else {
            return false
        }
        return MoveTarget.accepts(mailbox, threadOfAccount: dragged.accountID)
            && currentMailboxID(ofAccount: dragged.accountID) != mailbox.id
    }

    func toggleSpam(_ target: ThreadTarget) {
        guard target.canChangeSpam else {
            return
        }
        let id = target.id
        let isJunk = !target.isInSpam
        perform(
            MailEdit(
                actionName: target.spamTitle,
                message: isJunk ? "Moved to Spam" : "Not spam — moved to Inbox",
                threadID: id
            ) { store in
                Self.revert(of: try await store.setJunk(isJunk, for: [id]))
            })
    }

    func move(_ target: ThreadTarget, to mailbox: Mailbox) {
        guard target.canMove, MoveTarget.accepts(mailbox, threadOfAccount: target.accountID),
            mailbox.id != target.currentMailboxID
        else {
            return
        }
        let id = target.id
        let mailboxID = mailbox.id
        let name = mailbox.role?.displayName ?? mailbox.name
        isShowingMovePopover = false
        perform(
            MailEdit(actionName: "Move", message: "Moved to \(name)", threadID: id) { store in
                Self.revert(of: try await store.move([id], toMailbox: mailboxID))
            })
    }

    /// What a row dragged from the list carries.
    static func dragText(for id: MailThread.ID) -> String {
        "inbie-thread:\(id)"
    }

    /// Moves the thread dragged from the list onto a folder of its account.
    func dropThread(named text: String, on mailbox: Mailbox) {
        guard canDrop(on: mailbox), let dragged = draggedThread, text == Self.dragText(for: dragged.id),
            let target = target(for: dragged.id)
        else {
            return
        }
        draggedThread = nil
        move(target, to: mailbox)
    }

    /// The person started dragging a row of the list.
    func dragProvider(for summary: ThreadSummary) -> NSItemProvider {
        draggedThread = summary
        return NSItemProvider(object: Self.dragText(for: summary.id) as NSString)
    }

    /// Opens Move to… for the selected thread.
    func showMovePopover() {
        if selectedTarget?.canMove == true {
            isShowingMovePopover = true
        }
    }

    nonisolated static func revert(of move: MailboxMove) -> MailEdit.Revert? {
        guard !move.isEmpty else {
            return nil
        }
        return { try await $0.undo(move) }
    }
}
