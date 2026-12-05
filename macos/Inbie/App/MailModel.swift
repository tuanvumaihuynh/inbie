import InbieMail
import Observation
import SwiftUI
import os

@MainActor
@Observable
final class MailModel {
    private(set) var scope = MailScope.allInboxes
    var labelID: MailLabel.ID? {
        didSet {
            if labelID != oldValue {
                keepsOpenedThread = false
            }
        }
    }
    var unreadOnly = false {
        didSet {
            if unreadOnly != oldValue {
                keepsOpenedThread = false
            }
        }
    }
    var searchText = "" {
        didSet {
            if searchText != oldValue {
                keepsOpenedThread = false
            }
        }
    }

    private(set) var rows: [ThreadSummary] = []
    private(set) var listedView = ThreadQuery(scope: .allInboxes)
    private(set) var hasLoaded = false
    private(set) var thread: MailThread?
    private(set) var spaces: [Space] = []
    private(set) var labels: [MailLabel] = []
    private(set) var identities: [Identity] = []
    private(set) var routeCandidates: [RouteCandidate] = []
    private(set) var unreadCounts = UnreadCounts()
    private(set) var inboxThreadIDs: Set<MailThread.ID> = []
    private(set) var toast: Toast?
    var replyDraft: ReplyDraft?
    var composeDraft: ComposeDraft?
    var newSpaceDraft: NewSpaceDraft?
    /// Grows when the list should take the keyboard back.
    var listFocusRequests = 0

    /// The main window's, so Edit > Undo takes back mail actions.
    @ObservationIgnored weak var undoManager: UndoManager?

    private var openedThreadID: MailThread.ID? {
        didSet {
            // Leaving a thread discards the reply being written to it.
            if openedThreadID != oldValue {
                replyDraft = nil
            }
        }
    }
    // A thread the person opened stays under the Unread filter, although opening it marks it seen.
    private var keepsOpenedThread = false
    @ObservationIgnored private var latestReload = 0
    @ObservationIgnored private var loadedQuery: ThreadQuery?
    @ObservationIgnored private var lastWrite: Task<Void, Never>?
    @ObservationIgnored let store: any MailStore

    static let logger = Logger(subsystem: "dev.vumht.inbie", category: "mail")

    init(store: any MailStore) {
        self.store = store
    }

    var sidebarSelection: MailScope? {
        get { scope }
        set {
            guard let newValue, newValue != scope else {
                return
            }
            scope = newValue
            labelID = nil
            keepsOpenedThread = false
        }
    }

    /// Setting it is the person opening a thread, which marks the thread seen.
    var selectedThreadID: MailThread.ID? {
        get { openedThreadID }
        set {
            guard newValue != openedThreadID else {
                return
            }
            guard let newValue else {
                openedThreadID = nil
                keepsOpenedThread = true
                thread = nil
                return
            }
            open(newValue)
        }
    }

    /// The person opening a thread, also one the app had already selected for them.
    func open(_ id: MailThread.ID) {
        let isNewSelection = id != openedThreadID
        openedThreadID = id
        keepsOpenedThread = true
        guard isNewSelection || rows.contains(where: { $0.id == id && $0.hasUnread }) else {
            return
        }
        if isNewSelection {
            Task {
                await loadThread()
            }
        }
        enqueue { [self] in
            await markSeen(id)
        }
    }

    var query: ThreadQuery {
        ThreadQuery(
            scope: scope,
            labelID: labelID,
            unreadOnly: unreadOnly,
            searchText: searchText.isEmpty ? nil : searchText
        )
    }

    /// The main window takes one sheet at a time.
    var isShowingSheet: Bool {
        composeDraft != nil || newSpaceDraft != nil
    }

    var tabLabels: [MailLabel] {
        labels.filter(\.isTab)
    }

    func followChanges() async {
        for await _ in store.changes() {
            await reload()
        }
    }

    func reload() async {
        latestReload += 1
        let current = latestReload
        let query = query
        do {
            let spaces = try await store.spaces()
            let labels = try await store.labels()
            let identities = try await store.identities()
            let routeCandidates = try await store.routeCandidates()
            let unreadCounts = try await store.unreadCounts()
            let inbox = try await store.threads(matching: ThreadQuery(scope: .allInboxes), page: nil).threads
            let rows = try await listedThreads(matching: query)
            guard current == latestReload else {
                return
            }
            self.spaces = spaces
            self.labels = labels
            self.identities = identities
            self.routeCandidates = routeCandidates
            self.unreadCounts = unreadCounts
            inboxThreadIDs = Set(inbox.map(\.id))
            let previousRows = loadedQuery == query ? self.rows : []
            self.rows = rows
            listedView = ThreadQuery(scope: query.scope, labelID: query.labelID)
            loadedQuery = query
            hasLoaded = true
            selectRowIfNeeded(replacing: previousRows)
        } catch {
            Self.logger.error("load mail: \(error.localizedDescription, privacy: .public)")
        }
        await loadThread()
    }

    private func listedThreads(matching query: ThreadQuery) async throws -> [ThreadSummary] {
        let matching = try await store.threads(matching: query, page: nil).threads
        guard query.unreadOnly, keepsOpenedThread, let openedThreadID,
            !matching.contains(where: { $0.id == openedThreadID })
        else {
            return matching
        }
        var seenToo = query
        seenToo.unreadOnly = false
        return try await store.threads(matching: seenToo, page: nil).threads.filter {
            $0.hasUnread || $0.id == openedThreadID
        }
    }

    // Writes the storage directly: a thread the app picks is not marked seen, or the Unread filter
    // would mark one thread after another. When the selected row leaves the same view, the row now at
    // its index takes over.
    private func selectRowIfNeeded(replacing previousRows: [ThreadSummary]) {
        guard !rows.contains(where: { $0.id == openedThreadID }) else {
            return
        }
        let index = previousRows.firstIndex { $0.id == openedThreadID } ?? 0
        openedThreadID = rows.isEmpty ? nil : rows[min(index, rows.count - 1)].id
        keepsOpenedThread = false
    }

    private func loadThread() async {
        guard let id = openedThreadID else {
            thread = nil
            return
        }
        do {
            let loaded = try await store.thread(id: id)
            if id == openedThreadID {
                thread = loaded
            }
        } catch {
            if id == openedThreadID {
                thread = nil
            }
            Self.logger.error("load a thread: \(error.localizedDescription, privacy: .public)")
        }
    }

    func perform(_ edit: MailEdit) {
        apply(MailEditRecord(edit))
    }

    func addSenderRule(labelID: MailLabel.ID, sender: String) {
        enqueue { [self] in
            do {
                try await store.addSenderRule(labelID: labelID, sender: sender)
            } catch {
                Self.logger.error("add a sender rule: \(error.localizedDescription, privacy: .public)")
            }
        }
    }

    func latestSender(of id: MailThread.ID) async -> Address? {
        do {
            return try await store.thread(id: id).latestReceived?.from
        } catch {
            Self.logger.error("load a sender: \(error.localizedDescription, privacy: .public)")
            return nil
        }
    }

    func showToast(_ text: String, canUndo: Bool = false) {
        toast = Toast(text: text, canUndo: canUndo)
        AccessibilityNotification.Announcement(text).post()
    }

    func expireToast(_ id: Toast.ID) async {
        do {
            try await Task.sleep(for: .seconds(3))
        } catch {
            return
        }
        if toast?.id == id {
            toast = nil
        }
    }

    func undoFromToast() {
        toast = nil
        undoManager?.undo()
    }

    private func apply(_ record: MailEditRecord) {
        record.wasSelected = record.edit.threadID == openedThreadID
        // Registered before the write, while the undo manager still knows whether this is a redo.
        register(record) { model, record in model.revert(record) }
        enqueue { [self] in
            do {
                record.revert = try await record.edit.apply(store)
                if record.revert == nil {
                    undoManager?.removeAllActions(withTarget: record)
                } else {
                    showToast(record.edit.message, canUndo: undoManager != nil)
                }
            } catch {
                undoManager?.removeAllActions(withTarget: record)
                Self.logger.error("change a thread: \(error.localizedDescription, privacy: .public)")
            }
            await reload()
        }
    }

    private func revert(_ record: MailEditRecord) {
        register(record) { model, record in model.apply(record) }
        toast = nil
        enqueue { [self] in
            do {
                try await record.revert?(store)
                if record.wasSelected, try await isListed(record.edit.threadID) {
                    openedThreadID = record.edit.threadID
                    keepsOpenedThread = true
                }
            } catch {
                Self.logger.error("undo a change: \(error.localizedDescription, privacy: .public)")
            }
            await reload()
        }
    }

    private func register(
        _ record: MailEditRecord,
        inverse: @escaping @MainActor (MailModel, MailEditRecord) -> Void
    ) {
        // The closure holds the record: the undo manager does not retain its target.
        undoManager?.registerUndo(withTarget: record) { [weak self, record] _ in
            if let self {
                inverse(self, record)
            }
        }
        undoManager?.setActionName(record.edit.actionName)
    }

    private func isListed(_ id: MailThread.ID) async throws -> Bool {
        var query = query
        query.unreadOnly = false
        return try await store.threads(matching: query, page: nil).threads.contains { $0.id == id }
    }

    /// Writes run one at a time, in the order the person asked for them.
    func enqueue(_ write: @escaping @MainActor () async -> Void) {
        let previous = lastWrite
        lastWrite = Task {
            await previous?.value
            await write()
        }
    }

    private func markSeen(_ id: MailThread.ID) async {
        do {
            try await store.setSeen(true, for: [id])
        } catch {
            Self.logger.error("mark a thread seen: \(error.localizedDescription, privacy: .public)")
        }
    }
}
