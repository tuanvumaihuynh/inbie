import InbieMail
import Testing

struct MailboxOutlineTests {
    @Test
    func nestsMailboxesUnderTheirParents() {
        let mailboxes = [
            Mailbox(id: "1", accountID: "a", name: "INBOX", role: .inbox),
            Mailbox(id: "2", accountID: "a", name: "Work"),
            Mailbox(id: "3", accountID: "a", name: "Clients", path: "Work/Clients", parentID: "2"),
            Mailbox(id: "4", accountID: "a", name: "Acme", path: "Work/Clients/Acme", parentID: "3"),
            Mailbox(id: "5", accountID: "a", name: "Lost", parentID: "99"),
        ]

        let outline = MailboxNode.outline(of: mailboxes)

        #expect(outline.map(\.id) == ["1", "2", "5"])
        #expect(outline[0].children == nil)
        #expect(outline[1].children?.map(\.id) == ["3"])
        #expect(outline[1].children?.first?.children?.map(\.id) == ["4"])
    }

    @Test
    func aLoopInTheParentsEnds() {
        let mailboxes = [
            Mailbox(id: "1", accountID: "a", name: "Self", parentID: "1"),
            Mailbox(id: "2", accountID: "a", name: "A", parentID: "3"),
            Mailbox(id: "3", accountID: "a", name: "B", parentID: "2"),
        ]

        #expect(MailboxNode.outline(of: mailboxes).map(\.id) == ["1"])
    }

    @Test
    func callsJunkSpam() {
        #expect(MailboxRole.junk.displayName == "Spam")
    }
}
