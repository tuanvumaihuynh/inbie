import InbieCompose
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
                searchesServer = false
                owesServerSearch = false
            }
        }
    }
    /// Return was pressed in the search field, and its text has not changed since.
    private var searchesServer = false
    // The servers are asked once for each Return: what they find comes as a change, and the reload
    // for it must not ask them again.
    @ObservationIgnored private var owesServerSearch = false

    private(set) var rows: [ThreadSummary] = []
    private var nextPage: ThreadPage.Token?
    /// Grows each time the rows are replaced or extended.
    private(set) var rowsRevision = 0
    private(set) var listedView = ThreadQuery(scope: .allInboxes)
    private(set) var hasLoaded = false
    private(set) var thread: MailThread?
    private(set) var spaces: [Space] = []
    private(set) var labels: [MailLabel] = []
    private(set) var identities: [Identity] = []
    private(set) var accounts: [Account] = []
    /// Every account's mailboxes, in the order the store gives them.
    private(set) var mailboxes: [Mailbox] = []
    private(set) var unreadCounts = UnreadCounts()
    private(set) var toast: Toast?
    var undoableSends: [UndoableSend] = []
    private(set) var outbox: [OutboxMessage] = []
    /// True while a send is taken back, so no sheet opens where its message has to come back.
    var isTakingBackSend = false
    /// The messages open in compose windows.
    var composeSessions: [ComposeSession.ID: ComposeSession] = [:]
    @ObservationIgnored var openComposeWindow: OpenWindowAction?
    var newSpaceDraft: NewSpaceDraft?
    /// Grows when the list should take the keyboard back.
    var listFocusRequests = 0
    /// The Move to… popover of the reader's toolbar is open.
    var isShowingMovePopover = false
    /// The thread being dragged from the list, so a sidebar folder knows whether it takes the drop.
    @ObservationIgnored var draggedThread: ThreadSummary?
    /// The attachments being read or that failed, by reference.
    var attachmentLoads: [AttachmentReference: AttachmentLoad] = [:]

    /// Called with each thread the person opens.
    @ObservationIgnored var threadOpened: ((MailThread.ID) -> Void)?
    /// The main window's, so Edit > Undo takes back mail actions.
    @ObservationIgnored weak var undoManager: UndoManager?

    private var openedThreadID: MailThread.ID?
    // A thread the person opened stays under the Unread filter, although opening it marks it seen.
    private var keepsOpenedThread = false
    @ObservationIgnored private var latestReload = 0
    @ObservationIgnored private var loadedQuery: ThreadQuery?
    @ObservationIgnored private var loadingMoreRevision: Int?
    @ObservationIgnored private var lastWrite: Task<Void, Never>?
    @ObservationIgnored let store: any MailStore

    private static let retryDelay = Duration.seconds(5)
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
        threadOpened?(id)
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

    /// Opens a thread the person asked for outside the list, such as from a notification. A thread
    /// the list does not show opens in All Inboxes, with the filters off.
    func reveal(_ id: MailThread.ID) {
        if !rows.contains(where: { $0.id == id }) {
            sidebarSelection = .allInboxes
            labelID = nil
            unreadOnly = false
            searchText = ""
        }
        open(id)
    }

    var query: ThreadQuery {
        ThreadQuery(
            scope: scope,
            labelID: labelID,
            unreadOnly: unreadOnly,
            searchText: searchText.isEmpty ? nil : searchText,
            searchesServer: searchesServer
        )
    }

    var capabilities: MailStoreCapabilities {
        store.capabilities
    }

    var hasMoreRows: Bool {
        nextPage != nil
    }

    /// The main window takes one sheet at a time.
    var isShowingSheet: Bool {
        newSpaceDraft != nil || isTakingBackSend
    }

    var tabLabels: [MailLabel] {
        labels.filter(\.isTab)
    }

    func followChanges() async {
        for await _ in store.changes() {
            await reload()
        }
    }

    func followOutbox() async {
        for await messages in store.outbox() {
            outbox = messages
        }
    }

    /// The Space a thread is in. A store that routes no mail puts none in a Space.
    func space(of thread: MailThread) -> Space? {
        guard capabilities.contains(.spaceMoves) else {
            return nil
        }
        let id = thread.spaceID(among: spaces)
        return spaces.first { $0.id == id }
    }

    /// Return in the search field also asks every account's server.
    func searchServers() {
        guard !searchText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            return
        }
        let isRepeated = searchesServer
        owesServerSearch = true
        searchesServer = true
        // The first Return changes the query, which reloads on its own.
        if isRepeated {
            Task {
                await reload()
            }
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
            let accounts = try await store.accounts()
            let mailboxes = try await store.mailboxes()
            let unreadCounts = try await store.unreadCounts()
            let page = try await listedPage(matching: query)
            guard current == latestReload else {
                return
            }
            self.spaces = spaces
            self.labels = labels
            self.identities = identities
            self.accounts = accounts
            self.mailboxes = mailboxes
            self.unreadCounts = unreadCounts
            let previousRows = isListing(query) ? rows : []
            rows = page.threads
            nextPage = page.next
            rowsRevision += 1
            listedView = ThreadQuery(scope: query.scope, labelID: query.labelID)
            loadedQuery = query
            if query.searchesServer {
                owesServerSearch = false
            }
            hasLoaded = true
            selectRowIfNeeded(replacing: previousRows)
        } catch {
            Self.logger.error("load mail: \(error.localizedDescription, privacy: .public)")
        }
        await loadThread()
    }

    /// Adds the page after the listed rows.
    func loadMoreRows() {
        let revision = rowsRevision
        guard let token = nextPage, var query = loadedQuery, loadingMoreRevision != revision else {
            return
        }
        loadingMoreRevision = revision
        query.searchesServer = false
        Task {
            do {
                let page = try await pages(of: query, from: token) { !$0.isEmpty }
                // Rows that were replaced meanwhile ask for their own next page.
                guard revision == rowsRevision else {
                    return
                }
                let listed = Set(rows.map(\.id))
                rows += page.threads.filter { !listed.contains($0.id) }
                nextPage = page.next
                rowsRevision += 1
            } catch {
                Self.logger.error("load more mail: \(error.localizedDescription, privacy: .public)")
                try? await Task.sleep(for: Self.retryDelay)
                if revision == rowsRevision {
                    rowsRevision += 1
                }
            }
        }
    }

    private func isListing(_ query: ThreadQuery) -> Bool {
        var other = query
        other.searchesServer = loadedQuery?.searchesServer ?? false
        return loadedQuery == other
    }

    /// As many rows as are shown, so a reload does not cut the list back to its first page.
    private func listedPage(matching query: ThreadQuery) async throws -> ThreadPage {
        var request = query
        request.searchesServer = query.searchesServer && owesServerSearch
        var page: ThreadPage
        var wanted: Int
        repeat {
            wanted = isListing(query) ? rows.count : 0
            page = try await filteredPage(matching: request, atLeast: max(wanted, 1))
            request.searchesServer = false
            // More rows may have been added while these were read.
        } while page.next != nil && isListing(query) && rows.count > wanted
        return page
    }

    private func filteredPage(matching query: ThreadQuery, atLeast count: Int) async throws -> ThreadPage {
        var page = try await pages(of: query) { $0.count >= count }
        guard query.unreadOnly, keepsOpenedThread, let openedThreadID,
            !page.threads.contains(where: { $0.id == openedThreadID })
        else {
            return page
        }
        var seenToo = query
        seenToo.unreadOnly = false
        seenToo.searchesServer = false
        let previousDate = rows.first { $0.id == openedThreadID }?.date
        // The opened thread is looked for no further than where it was.
        let all = try await pages(of: seenToo) { threads in
            if threads.contains(where: { $0.id == openedThreadID }) {
                return true
            }
            guard let previousDate, let oldest = threads.last else {
                return threads.count > count
            }
            return oldest.date < previousDate
        }
        if let kept = all.threads.first(where: { $0.id == openedThreadID }) {
            let index = page.threads.firstIndex { ($0.date, $0.id) < (kept.date, kept.id) }
            page.threads.insert(kept, at: index ?? page.threads.endIndex)
        }
        return page
    }

    private func pages(
        of query: ThreadQuery,
        from start: ThreadPage.Token? = nil,
        until isEnough: @Sendable ([ThreadSummary]) -> Bool
    ) async throws -> ThreadPage {
        try await ThreadPage.joining(from: start, until: isEnough) { [store] token in
            var query = query
            // Only a first page asks the servers.
            query.searchesServer = query.searchesServer && token == nil
            return try await store.threads(matching: query, page: token)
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
                showToast(error.localizedDescription)
            }
        }
    }

    /// Load Images: the message keeps loading its remote images, also after it closes, in Spam too.
    func loadRemoteContent(of message: Message) {
        markOpenMessages(where: { $0.id == message.id }, as: { $0.allowsRemoteContent = true })
        enqueue { [self] in
            do {
                try await store.allowRemoteContent(inMessage: message.id)
            } catch {
                Self.logger.error("load remote content: \(error.localizedDescription, privacy: .public)")
                showToast(error.localizedDescription)
            }
        }
    }

    /// Always Load: mail from an address, or from a domain and its subdomains, loads its remote images
    /// when only trusted senders do. The open messages from it load at once.
    func trustSender(_ sender: String) {
        let trusted = TrustedSender(sender: sender.lowercased(), trustedAt: .now)
        markOpenMessages(where: { trusted.covers($0.from.email) }, as: { $0.isFromTrustedSender = true })
        enqueue { [self] in
            do {
                _ = try await store.trustSender(sender)
            } catch {
                Self.logger.error("trust a sender: \(error.localizedDescription, privacy: .public)")
                showToast(error.localizedDescription)
            }
        }
    }

    private func markOpenMessages(where isMarked: (Message) -> Bool, as mark: (inout Message) -> Void) {
        guard var thread else {
            return
        }
        for index in thread.messages.indices where isMarked(thread.messages[index]) {
            mark(&thread.messages[index])
        }
        self.thread = thread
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
                showToast(error.localizedDescription)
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
                showToast(error.localizedDescription)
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
        query.searchesServer = false
        let reach = rows.count
        let page = try await pages(of: query) { threads in
            threads.count > reach || threads.contains { $0.id == id }
        }
        return page.threads.contains { $0.id == id }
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
            showToast(error.localizedDescription)
        }
    }
}
