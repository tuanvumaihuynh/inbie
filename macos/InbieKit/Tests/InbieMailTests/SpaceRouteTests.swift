import InbieMail
import Testing

struct SpaceRouteTests {
    @Test(arguments: [
        ("support@acme.test", "support@acme.test"),
        ("  Support@Acme.TEST ", "support@acme.test"),
        ("root@localhost", "root@localhost"),
        ("*@acme.test", "*@acme.test"),
        ("*@Mail.Acme-Corp.test", "*@mail.acme-corp.test"),
    ])
    func takesWhatTheCoreTakes(typed: String, pattern: String) {
        #expect(Route(typed: typed)?.pattern == pattern)
    }

    @Test(arguments: [
        "",
        "   ",
        "acme.test",
        "@acme.test",
        "support@",
        "sup port@acme.test",
        "*@localhost",
        "*@",
        "*@-acme.test",
        "*@acme-.test",
        "*@acme..test",
        "*@.acme.test",
        "*@acme.test.",
        "*@acme_corp.test",
        "*support@acme.test",
        "support@*.acme.test",
    ])
    func refusesWhatTheCoreRefuses(typed: String) {
        #expect(Route(typed: typed) == nil)
    }

    private let spaces = [
        Space(
            id: "acme", name: "Acme", color: .blue, symbol: "briefcase", routes: [Route(pattern: "Support@acme.test")]
        ),
        Space(id: "all", name: "All", color: .gray, symbol: "globe", routes: [Route(pattern: "*@northwind.test")]),
    ]

    @Test(arguments: [
        ("support@acme.test", nil, "acme"),
        ("SUPPORT@ACME.TEST", nil, "acme"),
        ("support@acme.test", "acme", nil),
        ("*@northwind.test", nil, "all"),
        ("*@northwind.test", "all", nil),
        // A pattern only covers the address, so another Space can still take it.
        ("news@northwind.test", nil, nil),
        ("billing@acme.test", nil, nil),
    ])
    func aRouteBelongsToTheSpaceThatListsIt(pattern: String, editing: Space.ID?, owner: Space.ID?) {
        #expect(Space.listing(pattern, among: spaces, except: editing)?.id == owner)
    }

    @Test(arguments: [
        ("Studio", ["hello@studio.test"], true),
        ("  ", ["hello@studio.test"], false),
        ("Studio", [], false),
        ("", [], false),
    ])
    func createWaitsForANameAndARoute(name: String, patterns: [String], isReady: Bool) {
        let space = NewSpace(name: name, color: .teal, symbol: "star", routes: patterns.map { Route(pattern: $0) })

        #expect(space.isReady == isReady)
    }
}
