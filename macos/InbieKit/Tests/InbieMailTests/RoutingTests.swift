import Foundation
import InbieMail
import Testing

struct RoutingTests {
    private let spaces = [
        Space(id: "all", name: "All", color: .blue, symbol: "globe", routes: [Route(pattern: "*@app.test")]),
        Space(id: "help", name: "Help", color: .pink, symbol: "star", routes: [Route(pattern: "support@app.test")]),
    ]

    @Test(arguments: [
        ("support@app.test", "help"),
        ("Support@APP.test", "help"),
        ("billing@app.test", "all"),
        ("billing@sub.app.test", nil),
        ("billing@otherapp.test", nil),
        ("@app.test", nil),
        ("app.test", nil),
    ])
    func routesAReceivingAddress(address: String, spaceID: String?) {
        #expect(Space.receiving(address, among: spaces)?.id == spaceID)
        #expect(Space.receiving(address, among: spaces.reversed())?.id == spaceID)
    }

    @Test(arguments: [
        ("support@app.test", nil, "help"),
        ("support@app.test", "all", "all"),
        ("nobody@example.org", "help", "help"),
        ("nobody@example.org", nil, nil),
    ])
    func overrideBeatsRoutes(deliveredTo: String, override: String?, spaceID: String?) {
        let thread = MailThread(id: "t", spaceOverride: override, messages: [message("m", to: deliveredTo)])

        #expect(thread.spaceID(among: spaces) == spaceID)
    }

    @Test
    func aSentReplyDoesNotChangeTheSpace() {
        let thread = MailThread(
            id: "t",
            messages: [
                message("reply", to: "billing@app.test", mailbox: .sent, minute: 1),
                message("first", to: "support@app.test"),
            ]
        )

        #expect(thread.messages.map(\.id) == ["first", "reply"])
        #expect(thread.spaceID(among: spaces) == "help")
    }

    private func message(
        _ id: String,
        to deliveredTo: String,
        mailbox: MailboxRole = .inbox,
        minute: Int = 0
    ) -> Message {
        Message(
            id: id,
            threadID: "t",
            from: Address(email: "jane@example.com"),
            to: [Address(email: deliveredTo)],
            deliveredTo: deliveredTo,
            subject: "Hello",
            date: Date(timeIntervalSinceReferenceDate: TimeInterval(minute * 60)),
            isSeen: true,
            mailbox: mailbox,
            body: .plain("Hello")
        )
    }
}
