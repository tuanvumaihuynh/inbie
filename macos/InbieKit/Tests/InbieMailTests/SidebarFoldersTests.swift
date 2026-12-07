import InbieMail
import Testing

struct SidebarFoldersTests {
    private let gmail = Account(id: "g", email: "alex@northwind.test", provider: .gmail)
    private let imap = Account(id: "i", email: "alex@lumen.test", provider: .iCloud)
    private let empty = Account(id: "e", email: "alex@empty.test")

    private var mailboxes: [Mailbox] {
        [
            Mailbox(id: "g-inbox", accountID: "g", name: "INBOX", role: .inbox, unreadCount: 4),
            Mailbox(id: "g-junk", accountID: "g", name: "Spam", path: "[Gmail]/Spam", role: .junk, unreadCount: 2),
            Mailbox(id: "g-clients", accountID: "g", name: "Clients"),
            Mailbox(
                id: "g-acme", accountID: "g", name: "Acme", path: "Clients/Acme", parentID: "g-clients",
                unreadCount: 1),
            Mailbox(id: "g-studio", accountID: "g", name: "Studio", path: "Clients/Studio", parentID: "g-clients"),
            Mailbox(id: "g-receipts", accountID: "g", name: "Receipts", unreadCount: 2),
            Mailbox(id: "i-inbox", accountID: "i", name: "INBOX", role: .inbox),
            Mailbox(id: "i-archive", accountID: "i", name: "Archive", role: .archive),
            Mailbox(id: "i-taxes", accountID: "i", name: "Taxes"),
            Mailbox(id: "i-2026", accountID: "i", name: "2026", path: "Taxes/2026", parentID: "i-taxes"),
        ]
    }

    @Test
    func nestsEachAccountsFoldersWithoutTheRoles() {
        let sections = AccountFolders.sections(of: [gmail, imap, empty], mailboxes: mailboxes)

        #expect(sections.map(\.id) == ["g", "i", "e"])
        #expect(sections[0].folders.map(\.id) == ["g-clients", "g-receipts"])
        #expect(sections[0].folders[0].children?.map(\.id) == ["g-acme", "g-studio"])
        #expect(sections[1].folders.map(\.id) == ["i-taxes"])
        #expect(sections[1].folders[0].children?.map(\.id) == ["i-2026"])
        #expect(sections[2].folders.isEmpty)
    }

    @Test
    func totalsTheUnreadOfTheFoldersOnly() {
        let sections = AccountFolders.sections(of: [gmail, imap], mailboxes: mailboxes)

        #expect(sections.map(\.unreadCount) == [3, 0])
    }

    @Test
    func aCollapsedHeaderShowsTheTotal() {
        let sections = AccountFolders.sections(of: [gmail, imap], mailboxes: mailboxes)
        var collapsed = CollapsedAccounts()

        #expect(collapsed.headerCount(of: sections[0]) == 0)

        collapsed.setCollapsed(true, "g")
        #expect(collapsed.headerCount(of: sections[0]) == 3)
        #expect(collapsed.headerCount(of: sections[1]) == 0)

        collapsed.setCollapsed(false, "g")
        #expect(!collapsed.contains("g"))
    }

    @Test
    func keepsTheCollapsedAccountsAsText() {
        var collapsed = CollapsedAccounts()
        collapsed.setCollapsed(true, "i")
        collapsed.setCollapsed(true, "g")

        #expect(collapsed.rawValue == "g\ni")
        #expect(CollapsedAccounts(rawValue: collapsed.rawValue) == collapsed)
        #expect(CollapsedAccounts(rawValue: "").ids.isEmpty)
    }

    @Test
    func movesOnlyWithinTheThreadsAccount() {
        let targets = MoveTarget.targets(forAccount: "g", among: mailboxes)

        #expect(targets.map(\.id) == ["g-inbox", "g-clients", "g-acme", "g-studio", "g-receipts"])
        #expect(targets.map(\.depth) == [0, 0, 1, 1, 0])
        #expect(targets.allSatisfy { $0.mailbox.accountID == "g" })
        #expect(
            MoveTarget.targets(forAccount: "i", among: mailboxes).map(\.title) == ["Inbox", "Archive", "Taxes", "2026"])
        #expect(MoveTarget.targets(forAccount: nil, among: mailboxes).isEmpty)
    }

    @Test
    func searchMatchesThePathAndFlattens() {
        let targets = MoveTarget.targets(forAccount: "g", among: mailboxes)

        let found = MoveTarget.filter(targets, matching: "ac")
        #expect(found.map(\.path) == ["Clients/Acme"])
        #expect(found.map(\.depth) == [0])
        #expect(MoveTarget.filter(targets, matching: "REC").map(\.id) == ["g-receipts"])
        #expect(MoveTarget.filter(targets, matching: "inbox").map(\.title) == ["Inbox"])
        #expect(MoveTarget.filter(targets, matching: "  ").count == targets.count)
        #expect(MoveTarget.filter(targets, matching: "Taxes").isEmpty)
    }

    @Test
    func aFolderTakesDropsOnlyFromItsAccount() {
        let receipts = mailboxes[5]

        #expect(MoveTarget.accepts(receipts, threadOfAccount: "g"))
        #expect(!MoveTarget.accepts(receipts, threadOfAccount: "i"))
        #expect(!MoveTarget.accepts(receipts, threadOfAccount: nil))
    }
}
