import Foundation
import InbieMail

extension MailFixtures {
    static func olderInbox(now: Date) -> [MailThread] {
        func ago(_ minutes: Int) -> Date {
            now.addingTimeInterval(TimeInterval(-minutes * 60))
        }
        return [
            thread(
                "work-planning",
                [
                    Message(
                        id: "work-planning-1",
                        threadID: "work-planning",
                        from: Address(name: "Priya Nair", email: "priya.nair@northwind.test"),
                        to: [Address(name: "John Doe", email: "john.doe@northwind.test")],
                        deliveredTo: "john.doe@northwind.test",
                        subject: "Planning notes for next sprint",
                        date: ago(1440),
                        isSeen: true,
                        isAnswered: true,
                        mailbox: .inbox,
                        labelIDs: ["people", "sprint"],
                        body: .plain("Here are the notes from planning. We agreed to take the export work first.")
                    ),
                    Message(
                        id: "work-planning-2",
                        threadID: "work-planning",
                        from: Address(name: "John Doe", email: "john.doe@northwind.test"),
                        to: [Address(name: "Priya Nair", email: "priya.nair@northwind.test")],
                        deliveredTo: "john.doe@northwind.test",
                        subject: "Re: Planning notes for next sprint",
                        date: ago(1395),
                        isSeen: true,
                        mailbox: .sent,
                        body: .plain("Looks right to me. I will size the export work tomorrow.")
                    ),
                ]
            ),
            thread(
                "lumen-refund",
                [
                    Message(
                        id: "lumen-refund-1",
                        threadID: "lumen-refund",
                        from: Address(name: "Nina Okafor", email: "nina.okafor@example.net"),
                        to: [Address(name: "Lumen Support", email: "support@lumenapp.test")],
                        deliveredTo: "support@lumenapp.test",
                        subject: "Refund request for a duplicate order",
                        date: ago(1620),
                        isSeen: true,
                        mailbox: .inbox,
                        labelIDs: ["people", "support"],
                        body: .plain(
                            """
                            Hello, I was charged twice for the same order. Could you refund one of the charges?

                            Nina
                            """
                        )
                    )
                ]
            ),
            thread(
                "personal-trip",
                [
                    Message(
                        id: "personal-trip-1",
                        threadID: "personal-trip",
                        from: Address(name: "Jane Smith", email: "jane.smith@example.org"),
                        to: [Address(name: "John Doe", email: "john@example.com")],
                        deliveredTo: "john@example.com",
                        subject: "Photos from the lake weekend",
                        date: ago(1800),
                        isSeen: true,
                        isAnswered: true,
                        mailbox: .inbox,
                        labelIDs: ["people"],
                        body: .plain(
                            "I put the photos from the lake in the shared folder. The one with the canoe is my favorite."
                        )
                    ),
                    Message(
                        id: "personal-trip-2",
                        threadID: "personal-trip",
                        from: Address(name: "John Doe", email: "john@example.com"),
                        to: [Address(name: "Jane Smith", email: "jane.smith@example.org")],
                        deliveredTo: "john@example.com",
                        subject: "Re: Photos from the lake weekend",
                        date: ago(1770),
                        isSeen: true,
                        mailbox: .sent,
                        body: .plain("These are lovely. I am printing the canoe one.")
                    ),
                ]
            ),
            thread(
                "work-offsite",
                [
                    Message(
                        id: "work-offsite-1",
                        threadID: "work-offsite",
                        from: Address(name: "Priya Nair", email: "priya.nair@northwind.test"),
                        to: [Address(name: "John Doe", email: "john.doe@northwind.test")],
                        deliveredTo: "john.doe@northwind.test",
                        subject: "Client visit agenda",
                        date: ago(2880),
                        isSeen: true,
                        mailbox: .inbox,
                        labelIDs: ["work"],
                        body: .plain("Sharing the agenda for the client visit. We start at 9 and finish with a demo.")
                    )
                ]
            ),
            thread(
                "old-account",
                [
                    Message(
                        id: "old-account-1",
                        threadID: "old-account",
                        from: Address(name: "Lee Carter", email: "lee.carter@example.org"),
                        to: [Address(email: "old@example.org")],
                        deliveredTo: "old@example.org",
                        subject: "Your old account will be closed",
                        date: ago(3000),
                        isSeen: true,
                        mailbox: .inbox,
                        labelIDs: ["updates"],
                        body: .plain("This address has not been used in a while. Reply if you still want to keep it.")
                    )
                ]
            ),
            thread(
                "personal-pricing",
                [
                    Message(
                        id: "personal-pricing-1",
                        threadID: "personal-pricing",
                        from: Address(name: "Edgeport", email: "noreply@notify.edgeport.test"),
                        to: [Address(name: "John Doe", email: "john@example.com")],
                        deliveredTo: "john@example.com",
                        subject: "[Notice] Edgeport Insights pricing changes starting February 1, 2027",
                        date: ago(4380),
                        isSeen: true,
                        mailbox: .inbox,
                        labelIDs: ["updates"],
                        body: .html(FixtureDocument.pricingNotice.markup)
                    )
                ]
            ),
            thread(
                "work-security",
                [
                    Message(
                        id: "work-security-1",
                        threadID: "work-security",
                        from: Address(name: "Codeharbor", email: "notifications@codeharbor.test"),
                        to: [Address(name: "John Doe", email: "john.doe@northwind.test")],
                        deliveredTo: "john.doe@northwind.test",
                        subject: "New sign-in to your work account",
                        date: ago(4620),
                        isSeen: true,
                        mailbox: .inbox,
                        labelIDs: ["alerts", "security"],
                        body: .plain(
                            "A new sign-in to your account was seen from a new browser. If this was you, there is nothing to do."
                        )
                    )
                ]
            ),
            thread(
                "lumen-feature",
                [
                    Message(
                        id: "lumen-feature-1",
                        threadID: "lumen-feature",
                        from: Address(name: "Erin Walsh", email: "erin@quietfern.test"),
                        to: [Address(name: "Lumen Support", email: "support@lumenapp.test")],
                        deliveredTo: "support@lumenapp.test",
                        subject: "Feature idea: focus presets",
                        date: ago(5760),
                        isSeen: true,
                        isAnswered: true,
                        mailbox: .inbox,
                        labelIDs: ["people", "support"],
                        body: .plain(
                            """
                            Would you consider focus presets that change with the time of day?

                            Erin
                            """
                        )
                    ),
                    Message(
                        id: "lumen-feature-2",
                        threadID: "lumen-feature",
                        from: Address(name: "Lumen Support", email: "support@lumenapp.test"),
                        to: [Address(name: "Erin Walsh", email: "erin@quietfern.test")],
                        deliveredTo: "support@lumenapp.test",
                        subject: "Re: Feature idea: focus presets",
                        date: ago(5640),
                        isSeen: true,
                        mailbox: .sent,
                        body: .plain("Hi Erin, I like it. I have added it to the list.")
                    ),
                ]
            ),
            thread(
                "personal-reading",
                [
                    Message(
                        id: "personal-reading-1",
                        threadID: "personal-reading",
                        from: Address(name: "Weekend Reading", email: "digest@weekendreading.test"),
                        to: [Address(name: "John Doe", email: "jd@johndoe.test")],
                        deliveredTo: "jd@johndoe.test",
                        subject: "Five long reads for the weekend",
                        date: ago(6000),
                        isSeen: true,
                        mailbox: .inbox,
                        labelIDs: ["feeds"],
                        body: .plain(
                            "This week: maps, bread, night trains, tide tables, and a history of the index card.")
                    )
                ]
            ),
            thread(
                "old-newsletter",
                [
                    Message(
                        id: "old-newsletter-1",
                        threadID: "old-newsletter",
                        from: Address(name: "Weekend Reading", email: "digest@weekendreading.test"),
                        to: [Address(email: "old@example.org")],
                        deliveredTo: "old@example.org",
                        subject: "The monthly club bulletin",
                        date: ago(8640),
                        isSeen: true,
                        mailbox: .inbox,
                        labelIDs: ["feeds"],
                        body: .plain("News from the club: the spring meetup has a date.")
                    )
                ]
            ),
        ]
    }
}
