import Foundation
import InbieMail

extension MailFixtures {
    static func sent(now: Date) -> [MailThread] {
        func ago(_ minutes: Int) -> Date {
            now.addingTimeInterval(TimeInterval(-minutes * 60))
        }
        return [
            thread(
                "sent-quote",
                [
                    Message(
                        id: "sent-quote-1",
                        threadID: "sent-quote",
                        from: Address(name: "Lumen Support", email: "support@lumenapp.test"),
                        to: [Address(name: "Dana Whitfield", email: "dana@harborpine.test")],
                        deliveredTo: "support@lumenapp.test",
                        subject: "Quote for the team plan",
                        date: ago(2940),
                        isSeen: true,
                        mailbox: .sent,
                        body: .plain("Hi Dana, here is the quote for five seats.")
                    )
                ]
            ),
            thread(
                "sent-dinner",
                [
                    Message(
                        id: "sent-dinner-1",
                        threadID: "sent-dinner",
                        from: Address(name: "John Doe", email: "john@example.com"),
                        to: [Address(name: "Nina Okafor", email: "nina.okafor@example.net")],
                        deliveredTo: "john@example.com",
                        subject: "Dinner next week?",
                        date: ago(4440),
                        isSeen: true,
                        mailbox: .sent,
                        body: .plain("Are you free for dinner on Wednesday?")
                    )
                ]
            ),
            thread(
                "sent-report",
                [
                    Message(
                        id: "sent-report-1",
                        threadID: "sent-report",
                        from: Address(name: "John Doe", email: "john.doe@northwind.test"),
                        to: [Address(name: "Priya Nair", email: "priya.nair@northwind.test")],
                        deliveredTo: "john.doe@northwind.test",
                        subject: "Weekly status",
                        date: ago(7200),
                        isSeen: true,
                        mailbox: .sent,
                        body: .plain("Status for the week: the export work is on track.")
                    )
                ]
            ),
        ]
    }

    static func drafts(now: Date) -> [MailThread] {
        func ago(_ minutes: Int) -> Date {
            now.addingTimeInterval(TimeInterval(-minutes * 60))
        }
        return [
            thread(
                "draft-announcement",
                [
                    Message(
                        id: "draft-announcement-1",
                        threadID: "draft-announcement",
                        from: Address(name: "John at Kite", email: "hello@kitemail.test"),
                        to: [Address(name: "Alex Morgan", email: "alex@brightfold.test")],
                        deliveredTo: "hello@kitemail.test",
                        subject: "Announcing Kite 1.0",
                        date: ago(180),
                        isSeen: true,
                        mailbox: .drafts,
                        body: .plain("We are almost ready to share Kite 1.0.")
                    )
                ]
            ),
            thread(
                "draft-thanks",
                [
                    Message(
                        id: "draft-thanks-1",
                        threadID: "draft-thanks",
                        from: Address(name: "John Doe", email: "john@example.com"),
                        to: [Address(name: "Jane Smith", email: "jane.smith@example.org")],
                        deliveredTo: "john@example.com",
                        subject: "Thank you for the photos",
                        date: ago(1500),
                        isSeen: true,
                        mailbox: .drafts,
                        body: .plain("These are lovely. The canoe one should be framed.")
                    )
                ]
            ),
        ]
    }

    static func archive(now: Date) -> [MailThread] {
        func ago(_ minutes: Int) -> Date {
            now.addingTimeInterval(TimeInterval(-minutes * 60))
        }
        return [
            thread(
                "archive-receipt",
                [
                    Message(
                        id: "archive-receipt-1",
                        threadID: "archive-receipt",
                        from: Address(name: "Zonekeeper", email: "notices@zonekeeper.test"),
                        to: [Address(name: "John Doe", email: "jd@johndoe.test")],
                        deliveredTo: "jd@johndoe.test",
                        subject: "Receipt for your domain renewal",
                        date: ago(11520),
                        isSeen: true,
                        mailbox: .archive,
                        labelIDs: ["updates", "invoice"],
                        body: .plain("Your domain has been renewed for one year.")
                    )
                ]
            ),
            thread(
                "archive-kickoff",
                [
                    Message(
                        id: "archive-kickoff-1",
                        threadID: "archive-kickoff",
                        from: Address(name: "Alex Morgan", email: "alex@brightfold.test"),
                        to: [Address(name: "John Doe", email: "john.doe@northwind.test")],
                        deliveredTo: "john.doe@northwind.test",
                        subject: "Brightfold kickoff recap",
                        date: ago(17280),
                        isSeen: true,
                        mailbox: .archive,
                        labelIDs: ["people", "clients"],
                        body: .plain("Thanks for the kickoff. Here is the recap and the next steps.")
                    )
                ]
            ),
            thread(
                "archive-thanks",
                [
                    Message(
                        id: "archive-thanks-1",
                        threadID: "archive-thanks",
                        from: Address(name: "Erin Walsh", email: "erin@quietfern.test"),
                        to: [Address(name: "Lumen Support", email: "support@lumenapp.test")],
                        deliveredTo: "support@lumenapp.test",
                        subject: "Thanks for the quick fix",
                        date: ago(21600),
                        isSeen: true,
                        mailbox: .archive,
                        labelIDs: ["people", "support"],
                        body: .plain("The update fixed it. Thank you for the quick turnaround.")
                    )
                ]
            ),
        ]
    }

    static func trash(now: Date) -> [MailThread] {
        func ago(_ minutes: Int) -> Date {
            now.addingTimeInterval(TimeInterval(-minutes * 60))
        }
        return [
            thread(
                "trash-prize",
                [
                    Message(
                        id: "trash-prize-1",
                        threadID: "trash-prize",
                        from: Address(name: "Prize Desk", email: "win@prizedesk.test"),
                        to: [Address(name: "John Doe", email: "john@example.com")],
                        deliveredTo: "john@example.com",
                        subject: "Last chance to claim your prize",
                        date: ago(3180),
                        isSeen: false,
                        mailbox: .trash,
                        body: .plain("You have been selected. Claim before midnight.")
                    )
                ]
            ),
            thread(
                "trash-venue",
                [
                    Message(
                        id: "trash-venue-1",
                        threadID: "trash-venue",
                        from: Address(name: "Lee Carter", email: "lee.carter@example.org"),
                        to: [Address(name: "John Doe", email: "john@example.com")],
                        deliveredTo: "john@example.com",
                        subject: "Old venue booking",
                        date: ago(12960),
                        isSeen: true,
                        isFlagged: true,
                        mailbox: .trash,
                        labelIDs: ["people"],
                        body: .plain("Keeping the booking details here in case we need them again.")
                    )
                ]
            ),
            thread(
                "trash-digest",
                [
                    Message(
                        id: "trash-digest-1",
                        threadID: "trash-digest",
                        from: Address(name: "Weekend Reading", email: "digest@weekendreading.test"),
                        to: [Address(name: "John Doe", email: "jd@johndoe.test")],
                        deliveredTo: "jd@johndoe.test",
                        subject: "Last week in reading",
                        date: ago(15840),
                        isSeen: true,
                        mailbox: .trash,
                        labelIDs: ["feeds"],
                        body: .plain("Last week: lighthouses and seed libraries.")
                    )
                ]
            ),
        ]
    }
}
