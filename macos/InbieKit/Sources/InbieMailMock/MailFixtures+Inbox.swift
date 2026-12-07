import Foundation
import InbieMail

extension MailFixtures {
    static func recentInbox(now: Date) -> [MailThread] {
        func ago(_ minutes: Int) -> Date {
            now.addingTimeInterval(TimeInterval(-minutes * 60))
        }
        return [
            thread(
                "lumen-license",
                [
                    Message(
                        id: "lumen-license-1",
                        threadID: "lumen-license",
                        from: Address(name: "Jane Smith", email: "jane.smith@example.org"),
                        to: [Address(name: "Lumen Support", email: "support@lumenapp.test")],
                        deliveredTo: "support@lumenapp.test",
                        subject: "Moving my Lumen license to a second computer?",
                        date: ago(4320),
                        isSeen: true,
                        isAnswered: true,
                        mailbox: .inbox,
                        labelIDs: ["people"],
                        body: .plain(
                            """
                            Hi John,

                            Just upgraded to Lumen Pro. I love how quietly it sits in the menu bar.

                            Jane
                            """
                        )
                    ),
                    Message(
                        id: "lumen-license-2",
                        threadID: "lumen-license",
                        from: Address(name: "Lumen Support", email: "support@lumenapp.test"),
                        to: [Address(name: "Jane Smith", email: "jane.smith@example.org")],
                        deliveredTo: "support@lumenapp.test",
                        subject: "Re: Moving my Lumen license to a second computer?",
                        date: ago(4230),
                        isSeen: true,
                        mailbox: .sent,
                        body: .plain(
                            """
                            Hi Jane,

                            Thank you, that is great to hear.

                            John
                            """
                        )
                    ),
                    Message(
                        id: "lumen-license-3",
                        threadID: "lumen-license",
                        from: Address(name: "Jane Smith", email: "jane.smith@example.org"),
                        to: [Address(name: "Lumen Support", email: "support@lumenapp.test")],
                        deliveredTo: "support@lumenapp.test",
                        subject: "Re: Moving my Lumen license to a second computer?",
                        date: ago(12),
                        isSeen: false,
                        isFlagged: true,
                        mailbox: .inbox,
                        labelIDs: ["people", "support"],
                        body: .plain(
                            """
                            Hi John,

                            Does one Lumen Pro license cover both my office computer and my travel laptop, or do I need a second seat?

                            I fly out tomorrow morning.

                            Jane
                            """
                        )
                    ),
                ]
            ),
            thread(
                "kite-review",
                [
                    Message(
                        id: "kite-review-1",
                        threadID: "kite-review",
                        from: Address(name: "Shelfmarket Review", email: "review@shelfmarket.test"),
                        to: [Address(name: "John at Kite", email: "hello@kitemail.test")],
                        deliveredTo: "hello@kitemail.test",
                        subject: "Action needed: Kite 0.9 is waiting for review",
                        date: ago(20),
                        isSeen: false,
                        isFlagged: true,
                        mailbox: .inbox,
                        labelIDs: ["alerts", "review"],
                        body: .plain(
                            """
                            Hello John,

                            Before we approve build 0.9 (42) for outside testers, please add a short note explaining how the app reads mail.

                            Shelfmarket Review
                            """
                        )
                    )
                ]
            ),
            thread(
                "lumen-payout",
                [
                    Message(
                        id: "lumen-payout-1",
                        threadID: "lumen-payout",
                        from: Address(name: "Ledgerleaf", email: "payouts@ledgerleaf.test"),
                        to: [Address(name: "Lumen", email: "billing@lumenapp.test")],
                        deliveredTo: "billing@lumenapp.test",
                        subject: "Your payout of $1,420.00 is on the way",
                        date: ago(26),
                        isSeen: false,
                        mailbox: .inbox,
                        labelIDs: ["updates", "payout"],
                        body: .plain(
                            """
                            Hi John,

                            A payout of $1,420.00 for 49 charges is on its way to your account. The statement is attached.
                            """
                        ),
                        attachments: [
                            Attachment(
                                id: "lumen-payout-1-file", fileName: "payout-statement.pdf", byteCount: 151552,
                                mimeType: "application/pdf")
                        ]
                    )
                ]
            ),
            thread(
                "work-pool",
                [
                    Message(
                        id: "work-pool-1",
                        threadID: "work-pool",
                        from: Address(name: "Sam Rivera", email: "sam.rivera@northwind.test"),
                        to: [Address(name: "John Doe", email: "john.doe@northwind.test")],
                        deliveredTo: "john.doe@northwind.test",
                        subject: "Quick check on the connection pool change",
                        date: ago(300),
                        isSeen: true,
                        isAnswered: true,
                        mailbox: .inbox,
                        labelIDs: ["people", "pr"],
                        body: .plain(
                            "John, I have a draft of the retry change for the connection pool. Can I send it your way today?"
                        )
                    ),
                    Message(
                        id: "work-pool-2",
                        threadID: "work-pool",
                        from: Address(name: "John Doe", email: "john.doe@northwind.test"),
                        to: [Address(name: "Sam Rivera", email: "sam.rivera@northwind.test")],
                        deliveredTo: "john.doe@northwind.test",
                        subject: "Re: Quick check on the connection pool change",
                        date: ago(240),
                        isSeen: true,
                        mailbox: .sent,
                        body: .plain("Sure, send it over.")
                    ),
                    Message(
                        id: "work-pool-3",
                        threadID: "work-pool",
                        from: Address(name: "Sam Rivera", email: "sam.rivera@northwind.test"),
                        to: [Address(name: "John Doe", email: "john.doe@northwind.test")],
                        deliveredTo: "john.doe@northwind.test",
                        subject: "Re: Quick check on the connection pool change",
                        date: ago(33),
                        isSeen: false,
                        mailbox: .inbox,
                        labelIDs: ["people", "pr"],
                        body: .plain(
                            """
                            Pushed the backoff tweak you asked for. The soak test has been green for 40 minutes. Could you look before the 11:00 release?

                            Sam
                            """
                        )
                    ),
                ]
            ),
            thread(
                "personal-coffee",
                [
                    Message(
                        id: "personal-coffee-1",
                        threadID: "personal-coffee",
                        from: Address(name: "Omar Haddad", email: "omar@example.com"),
                        to: [Address(name: "John Doe", email: "john@example.com")],
                        deliveredTo: "john@example.com",
                        subject: "Coffee on Saturday morning?",
                        date: ago(38),
                        isSeen: false,
                        mailbox: .inbox,
                        labelIDs: ["people"],
                        body: .plain(
                            """
                            Long time! Are you free around 10 on Saturday for coffee at the corner place? I would love to hear what you are building.

                            Omar
                            """
                        )
                    )
                ]
            ),
            thread(
                "kite-ci",
                [
                    Message(
                        id: "kite-ci-1",
                        threadID: "kite-ci",
                        from: Address(name: "Codeharbor", email: "notifications@codeharbor.test"),
                        to: [Address(name: "John at Kite", email: "hello@kitemail.test")],
                        deliveredTo: "hello@kitemail.test",
                        subject: "[john/kite] Run failed: CI - main (abc1234)",
                        date: ago(41),
                        isSeen: false,
                        mailbox: .inbox,
                        labelIDs: ["alerts", "alert"],
                        body: .html(FixtureDocument.ciFailure.markup)
                    )
                ]
            ),
            thread(
                "work-ticket",
                [
                    Message(
                        id: "work-ticket-1",
                        threadID: "work-ticket",
                        from: Address(name: "Ticketfern", email: "updates@ticketfern.test"),
                        to: [Address(name: "John Doe", email: "john.doe@northwind.test")],
                        deliveredTo: "john.doe@northwind.test",
                        subject: "[CORE-1492] Retry window moved to In Review",
                        date: ago(47),
                        isSeen: false,
                        mailbox: .inbox,
                        labelIDs: ["updates", "sprint"],
                        body: .plain(
                            "Sam Rivera moved CORE-1492 to In Review and commented: the load test passed with failover on."
                        )
                    )
                ]
            ),
            thread(
                "kite-dns",
                [
                    Message(
                        id: "kite-dns-1",
                        threadID: "kite-dns",
                        from: Address(name: "Zonekeeper", email: "notices@zonekeeper.test"),
                        to: [Address(name: "John at Kite", email: "hello@kitemail.test")],
                        deliveredTo: "hello@kitemail.test",
                        subject: "Mail records verified for kitemail.test",
                        date: ago(55),
                        isSeen: true,
                        mailbox: .inbox,
                        labelIDs: ["updates", "security"],
                        body: .plain("Mail routing for kitemail.test is healthy. All sender checks passed.")
                    )
                ]
            ),
            thread(
                "lumen-invoice",
                [
                    Message(
                        id: "lumen-invoice-1",
                        threadID: "lumen-invoice",
                        from: Address(name: "Dana Whitfield", email: "dana@harborpine.test"),
                        to: [Address(name: "Lumen", email: "billing@lumenapp.test")],
                        deliveredTo: "billing@lumenapp.test",
                        subject: "VAT invoice needed for 3 seats",
                        date: ago(65),
                        isSeen: false,
                        mailbox: .inbox,
                        labelIDs: ["people", "invoice", "support"],
                        body: .plain(
                            """
                            Hi there,

                            We bought 3 seats of Lumen Pro for our studio. Could you reissue the invoice with our VAT number on it?

                            Dana
                            """
                        )
                    )
                ]
            ),
            thread(
                "kite-incident",
                [
                    Message(
                        id: "kite-incident-1",
                        threadID: "kite-incident",
                        from: Address(name: "Pagewren", email: "alerts@pagewren.test"),
                        to: [Address(email: "ops@kitemail.test")],
                        deliveredTo: "ops@kitemail.test",
                        subject: "[Resolved] Sync relay latency spike",
                        date: ago(70),
                        isSeen: false,
                        mailbox: .inbox,
                        labelIDs: ["alerts", "alert"],
                        body: .plain(
                            "Incident 204 resolved itself after 3 minutes. Handshake times are back to normal.")
                    )
                ]
            ),
            thread(
                "kite-pr",
                [
                    Message(
                        id: "kite-pr-1",
                        threadID: "kite-pr",
                        from: Address(name: "Sam Rivera", email: "notifications@codeharbor.test"),
                        to: [Address(name: "John at Kite", email: "hello@kitemail.test")],
                        deliveredTo: "hello@kitemail.test",
                        subject: "[john/kite] Retry failed uploads with backoff (PR #12)",
                        date: ago(140),
                        isSeen: true,
                        mailbox: .inbox,
                        labelIDs: ["updates", "pr"],
                        body: .plain("I opened this for the upload retries. The bot should look at it first.")
                    ),
                    Message(
                        id: "kite-pr-2",
                        threadID: "kite-pr",
                        from: Address(name: "reviewbot", email: "notifications@codeharbor.test"),
                        to: [Address(name: "John at Kite", email: "hello@kitemail.test")],
                        deliveredTo: "hello@kitemail.test",
                        subject: "Re: [john/kite] Retry failed uploads with backoff (PR #12)",
                        date: ago(77),
                        isSeen: true,
                        mailbox: .inbox,
                        labelIDs: ["updates", "pr"],
                        body: .html(FixtureDocument.pullRequestReview.markup)
                    ),
                ]
            ),
            thread(
                "lumen-code",
                [
                    Message(
                        id: "lumen-code-1",
                        threadID: "lumen-code",
                        from: Address(name: "Ledgerleaf", email: "no-reply@ledgerleaf.test"),
                        to: [Address(name: "Lumen", email: "billing@lumenapp.test")],
                        deliveredTo: "billing@lumenapp.test",
                        subject: "Your sign-in code is 482 913",
                        date: ago(81),
                        isSeen: true,
                        mailbox: .inbox,
                        labelIDs: ["alerts", "otp"],
                        body: .plain("Enter 482 913 to finish signing in. The code expires in 10 minutes.")
                    )
                ]
            ),
            thread(
                "personal-receipt",
                [
                    Message(
                        id: "personal-receipt-1",
                        threadID: "personal-receipt",
                        from: Address(name: "Fernlight Labs Inc", email: "invoice+statements@paylane.test"),
                        to: [Address(name: "John Doe", email: "john@example.com")],
                        deliveredTo: "john@example.com",
                        subject: "Your receipt from Fernlight Labs Inc #3816-0542",
                        date: ago(86),
                        isSeen: false,
                        mailbox: .inbox,
                        labelIDs: ["updates", "invoice"],
                        body: .html(FixtureDocument.receipt.markup),
                        attachments: [
                            Attachment(
                                id: "personal-receipt-1-invoice",
                                fileName: "Invoice-QX7D2M4P-0007.pdf",
                                byteCount: 48128,
                                mimeType: "application/pdf"
                            ),
                            Attachment(
                                id: "personal-receipt-1-receipt",
                                fileName: "Receipt-3816-0542.pdf",
                                byteCount: 52224,
                                mimeType: "application/pdf"
                            ),
                        ]
                    )
                ]
            ),
            thread(
                "kite-feedback",
                [
                    Message(
                        id: "kite-feedback-1",
                        threadID: "kite-feedback",
                        from: Address(name: "Alex Morgan", email: "alex@brightfold.test"),
                        to: [Address(name: "John at Kite", email: "hello@kitemail.test")],
                        deliveredTo: "hello@kitemail.test",
                        subject: "Early beta feedback on Kite",
                        date: ago(98),
                        isSeen: false,
                        mailbox: .inbox,
                        labelIDs: ["people", "support"],
                        body: .plain(
                            """
                            Been running the beta all week. Spaces finally tamed my catch-all domain. Is support for more servers planned?

                            I attached a screenshot of my sidebar.

                            Alex
                            """
                        ),
                        attachments: [
                            Attachment(
                                id: "kite-feedback-1-file", fileName: "kite-sidebar.png", byteCount: 339968,
                                mimeType: "image/png")
                        ]
                    )
                ]
            ),
            thread(
                "work-contract",
                [
                    Message(
                        id: "work-contract-1",
                        threadID: "work-contract",
                        from: Address(name: "Alex Morgan", email: "alex@brightfold.test"),
                        to: [Address(name: "John Doe", email: "john.doe@northwind.test")],
                        deliveredTo: "john.doe@northwind.test",
                        subject: "Draft statement of work for Brightfold",
                        date: ago(130),
                        isSeen: false,
                        mailbox: .inbox,
                        labelIDs: ["people", "clients"],
                        body: .plain(
                            """
                            John, the draft statement of work is ready. Could you check the milestones in section 3?

                            Alex
                            """
                        )
                    )
                ]
            ),
        ]
    }
}
