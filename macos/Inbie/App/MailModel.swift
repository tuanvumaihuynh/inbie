import InbieMail
import Observation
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
    private(set) var unreadCounts = UnreadCounts()

    private var openedThreadID: MailThread.ID?
    // A thread the person opened stays under the Unread filter, although opening it marks it seen.
    private var keepsOpenedThread = false
    @ObservationIgnored private var latestReload = 0
    @ObservationIgnored private let store: any MailStore

    private static let logger = Logger(subsystem: "dev.vumht.inbie", category: "mail")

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
            openedThreadID = newValue
            keepsOpenedThread = true
            guard let newValue else {
                thread = nil
                return
            }
            Task {
                await loadThread()
                await markSeen(newValue)
            }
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
            let unreadCounts = try await store.unreadCounts()
            let rows = try await listedThreads(matching: query)
            guard current == latestReload else {
                return
            }
            self.spaces = spaces
            self.labels = labels
            self.identities = identities
            self.unreadCounts = unreadCounts
            self.rows = rows
            listedView = ThreadQuery(scope: query.scope, labelID: query.labelID)
            hasLoaded = true
            selectFirstRowIfNeeded()
        } catch {
            Self.logger.error("load mail: \(error.localizedDescription, privacy: .public)")
        }
        await loadThread()
    }

    private func listedThreads(matching query: ThreadQuery) async throws -> [ThreadSummary] {
        let matching = try await store.threads(matching: query)
        guard query.unreadOnly, keepsOpenedThread, let openedThreadID,
            !matching.contains(where: { $0.id == openedThreadID })
        else {
            return matching
        }
        var seenToo = query
        seenToo.unreadOnly = false
        return try await store.threads(matching: seenToo).filter { $0.hasUnread || $0.id == openedThreadID }
    }

    // Writes the storage directly: a thread the app picks is not marked seen, or the Unread filter
    // would mark one thread after another.
    private func selectFirstRowIfNeeded() {
        guard !rows.contains(where: { $0.id == openedThreadID }) else {
            return
        }
        openedThreadID = rows.first?.id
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

    private func markSeen(_ id: MailThread.ID) async {
        do {
            try await store.setSeen(true, for: [id])
        } catch {
            Self.logger.error("mark a thread seen: \(error.localizedDescription, privacy: .public)")
        }
    }
}
