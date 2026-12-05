import InbieMail

extension MailModel {
    var selectedTarget: ThreadTarget? {
        selectedThreadID.flatMap(target(for:))
    }

    var menuContent: MenuContent {
        MenuContent(
            target: selectedTarget,
            spaces: spaces,
            labels: labels,
            capabilities: capabilities,
            unreadOnly: unreadOnly,
            isShowingSheet: isShowingSheet
        )
    }

    func target(for id: MailThread.ID) -> ThreadTarget? {
        guard let summary = rows.first(where: { $0.id == id }) else {
            return nil
        }
        return ThreadTarget(
            id: id,
            hasUnread: summary.hasUnread,
            isFlagged: summary.isFlagged,
            spaceID: summary.spaceID,
            labelIDs: Set(summary.labelIDs),
            // Only a loaded thread can say that it holds nothing but drafts.
            canReply: thread?.id != id || thread?.messageToAnswer != nil,
            canArchive: canArchive(id),
            canDelete: listedView.scope != .mailbox(.trash),
            canRemoveFromSpace: canRemoveFromSpace(summary)
        )
    }

    /// Moves the selection by `offset` rows, as far as the list goes.
    func openRow(offsetBy offset: Int) -> MailThread.ID? {
        guard !rows.isEmpty else {
            return nil
        }
        let current = rows.firstIndex { $0.id == selectedThreadID }
        let index = current.map { min(max($0 + offset, 0), rows.count - 1) } ?? 0
        open(rows[index].id)
        return rows[index].id
    }

    func archive(_ target: ThreadTarget) {
        guard target.canArchive else {
            return
        }
        let id = target.id
        perform(
            MailEdit(actionName: "Archive", message: "Archived", threadID: id) { store in
                Self.revert(of: try await store.archive([id]))
            })
    }

    func moveToTrash(_ target: ThreadTarget) {
        guard target.canDelete else {
            return
        }
        let id = target.id
        perform(
            MailEdit(actionName: "Move to Trash", message: "Moved to Trash", threadID: id) { store in
                Self.revert(of: try await store.delete([id]))
            })
    }

    func toggleSeen(_ target: ThreadTarget) {
        let id = target.id
        let isSeen = target.hasUnread
        perform(
            MailEdit(
                actionName: target.seenTitle,
                message: isSeen ? "Marked as Read" : "Marked as Unread",
                threadID: id
            ) { store in
                try await store.setSeen(isSeen, for: [id])
                return { try await $0.setSeen(!isSeen, for: [id]) }
            })
    }

    func toggleFlag(_ target: ThreadTarget) {
        let id = target.id
        let isFlagged = !target.isFlagged
        perform(
            MailEdit(actionName: target.flagTitle, message: isFlagged ? "Flagged" : "Unflagged", threadID: id) {
                store in
                try await store.setFlagged(isFlagged, for: [id])
                return { try await $0.setFlagged(!isFlagged, for: [id]) }
            })
    }

    func move(_ id: MailThread.ID, toSpace spaceID: Space.ID?) {
        guard let target = target(for: id), target.spaceID != spaceID else {
            return
        }
        let changedID = spaceID ?? target.spaceID
        guard let name = spaces.first(where: { $0.id == changedID })?.name else {
            return
        }
        let message = spaceID == nil ? "Removed from \(name)" : "Moved to \(name)"
        let spaces = spaces
        perform(
            MailEdit(actionName: "Move to Space", message: message, threadID: id) { store in
                let thread = try await store.thread(id: id)
                var moved = thread
                moved.spaceOverride = spaceID
                guard moved.spaceID(among: spaces) != thread.spaceID(among: spaces) else {
                    return nil
                }
                let previous = thread.spaceOverride
                try await store.move([id], toSpace: spaceID)
                return { try await $0.move([id], toSpace: previous) }
            })
    }

    func setLabel(_ labelID: MailLabel.ID, isOn: Bool, on id: MailThread.ID) {
        guard let target = target(for: id), target.labelIDs.contains(labelID) != isOn,
            let name = labels.first(where: { $0.id == labelID })?.name
        else {
            return
        }
        let added: Set<MailLabel.ID> = isOn ? [labelID] : []
        let removed: Set<MailLabel.ID> = isOn ? [] : [labelID]
        perform(
            MailEdit(actionName: "Label", message: isOn ? "Added \(name)" : "Removed \(name)", threadID: id) { store in
                try await store.updateLabels(of: [id], adding: added, removing: removed)
                return { try await $0.updateLabels(of: [id], adding: removed, removing: added) }
            })
    }

    func copyForAgent() {
        showToast("Copy for Agent is coming soon")
    }

    subscript(isThread id: MailThread.ID, inSpace spaceID: Space.ID?) -> Bool {
        get { target(for: id).map { $0.spaceID == spaceID } ?? false }
        // Choosing the checked item again asks for the same Space, so the new value says nothing.
        set { move(id, toSpace: spaceID) }
    }

    subscript(isThread id: MailThread.ID, labeled labelID: MailLabel.ID) -> Bool {
        get { target(for: id)?.labelIDs.contains(labelID) ?? false }
        set { setLabel(labelID, isOn: newValue, on: id) }
    }

    private nonisolated static func revert(of move: MailboxMove) -> MailEdit.Revert? {
        guard !move.previousMailboxes.isEmpty else {
            return nil
        }
        return { try await $0.undo(move) }
    }

    /// Outside the inbox's own views only a loaded thread can say that it holds no inbox mail.
    /// Archiving a thread that holds none changes nothing.
    private func canArchive(_ id: MailThread.ID) -> Bool {
        if listedView.scope == .allInboxes || listedView.scope == .mailbox(.inbox) {
            return true
        }
        guard let thread, thread.id == id else {
            return true
        }
        return thread.messages.contains { $0.mailbox == .inbox }
    }

    /// Whether clearing the Space override would change the thread's Space. A route keeps it there.
    private func canRemoveFromSpace(_ summary: ThreadSummary) -> Bool {
        guard let spaceID = summary.spaceID else {
            return false
        }
        if var shown = thread, shown.id == summary.id {
            shown.spaceOverride = nil
            return shown.spaceID(among: spaces) != spaceID
        }
        return Space.receiving(summary.deliveredTo, among: spaces)?.id != spaceID
    }
}
