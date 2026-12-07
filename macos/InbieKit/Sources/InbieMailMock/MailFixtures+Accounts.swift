import Foundation
import InbieMail

extension MailFixtures {
    static let gmailAccountID = "1"
    static let imapAccountID = "2"

    static let accounts = [
        Account(
            id: gmailAccountID,
            email: "john@example.com",
            provider: .gmail,
            incoming: MailServer(host: "imap.gmail.com", port: 993, security: .tls),
            outgoing: MailServer(host: "smtp.gmail.com", port: 465, security: .tls),
            username: "john@example.com",
            status: .ok
        ),
        Account(
            id: imapAccountID,
            email: "john.doe@northwind.test",
            provider: .other,
            incoming: MailServer(host: "imap.northwind.test", port: 993, security: .tls),
            outgoing: MailServer(host: "smtp.northwind.test", port: 587, security: .startTLS),
            username: "john.doe",
            status: .ok
        ),
    ]

    /// Gmail's mailboxes with a role, then its labels nested under Work; the IMAP account's, then its
    /// folders nested under Projects and Taxes.
    static let mailboxes = [
        Mailbox(id: "1-inbox", accountID: gmailAccountID, name: "INBOX", role: .inbox),
        Mailbox(id: "1-drafts", accountID: gmailAccountID, name: "Drafts", path: "[Gmail]/Drafts", role: .drafts),
        Mailbox(id: "1-sent", accountID: gmailAccountID, name: "Sent Mail", path: "[Gmail]/Sent Mail", role: .sent),
        Mailbox(id: "1-all", accountID: gmailAccountID, name: "All Mail", path: "[Gmail]/All Mail", role: .all),
        Mailbox(id: "1-junk", accountID: gmailAccountID, name: "Spam", path: "[Gmail]/Spam", role: .junk),
        Mailbox(id: "1-trash", accountID: gmailAccountID, name: "Trash", path: "[Gmail]/Trash", role: .trash),
        Mailbox(id: "1-receipts", accountID: gmailAccountID, name: "Receipts"),
        Mailbox(id: "1-travel", accountID: gmailAccountID, name: "Travel"),
        Mailbox(id: "1-work", accountID: gmailAccountID, name: "Work"),
        Mailbox(id: "1-clients", accountID: gmailAccountID, name: "Clients", path: "Work/Clients", parentID: "1-work"),
        Mailbox(
            id: "1-acme", accountID: gmailAccountID, name: "Acme", path: "Work/Clients/Acme", parentID: "1-clients"),
        Mailbox(id: "2-inbox", accountID: imapAccountID, name: "INBOX", role: .inbox),
        Mailbox(id: "2-drafts", accountID: imapAccountID, name: "Drafts", role: .drafts),
        Mailbox(id: "2-sent", accountID: imapAccountID, name: "Sent", role: .sent),
        Mailbox(id: "2-archive", accountID: imapAccountID, name: "Archive", role: .archive),
        Mailbox(id: "2-junk", accountID: imapAccountID, name: "Junk", role: .junk),
        Mailbox(id: "2-trash", accountID: imapAccountID, name: "Trash", role: .trash),
        Mailbox(id: "2-projects", accountID: imapAccountID, name: "Projects"),
        Mailbox(
            id: "2-export", accountID: imapAccountID, name: "Export", path: "Projects/Export", parentID: "2-projects"),
        Mailbox(id: "2-taxes", accountID: imapAccountID, name: "Taxes"),
        Mailbox(id: "2-taxes-2026", accountID: imapAccountID, name: "2026", path: "Taxes/2026", parentID: "2-taxes"),
    ]

    /// The threads each label or folder holds at first.
    static let folderThreads: [Mailbox.ID: [MailThread.ID]] = [
        "1-receipts": ["personal-receipt", "archive-receipt"],
        "1-travel": ["personal-trip"],
        "1-clients": ["kite-review"],
        "1-acme": ["invoice-po"],
        "2-projects": ["archive-kickoff"],
    ]

    /// The Northwind address reaches the IMAP account; every other address reaches Gmail, also
    /// through forwarding.
    static func accountID(receivingAt address: String) -> Account.ID {
        address.lowercased().hasSuffix("@northwind.test") ? imapAccountID : gmailAccountID
    }

    static func spam(now: Date) -> [MailThread] {
        func ago(_ minutes: Int) -> Date {
            now.addingTimeInterval(TimeInterval(-minutes * 60))
        }
        return [
            thread(
                "spam-gift-card",
                [
                    Message(
                        id: "spam-gift-card-1",
                        threadID: "spam-gift-card",
                        from: Address(name: "Rewards Center", email: "win@prize-alerts.test"),
                        to: [Address(email: "john@example.com")],
                        deliveredTo: "john@example.com",
                        subject: "Claim your $500 gift card today",
                        date: ago(160),
                        isSeen: false,
                        mailbox: .junk,
                        body: .plain(
                            "You have been selected! Confirm your shipping details to claim your $500 gift card.")
                    )
                ]
            ),
            thread(
                "spam-partnership",
                [
                    Message(
                        id: "spam-partnership-1",
                        threadID: "spam-partnership",
                        from: Address(name: "Elena Ortiz", email: "elena@brightlabs.test"),
                        to: [Address(name: "John Doe", email: "john@example.com")],
                        deliveredTo: "john@example.com",
                        subject: "Re: Partnership intro",
                        date: ago(1500),
                        isSeen: false,
                        mailbox: .junk,
                        body: .plain(
                            """
                            Hi John,

                            Following up on the intro from Jordan. Would Thursday at 3 work for a call?

                            Elena
                            """
                        )
                    )
                ]
            ),
            thread(
                "spam-parcel",
                [
                    Message(
                        id: "spam-parcel-1",
                        threadID: "spam-parcel",
                        from: Address(name: "Delivery Notice", email: "notice@parcel-hold.test"),
                        to: [Address(email: "john.doe@northwind.test")],
                        deliveredTo: "john.doe@northwind.test",
                        subject: "Your parcel is on hold",
                        date: ago(4400),
                        isSeen: true,
                        mailbox: .junk,
                        body: .plain("Pay the $1.99 redelivery fee to release your parcel.")
                    )
                ]
            ),
        ]
    }

    static func attachments(now: Date) -> [MailThread] {
        [
            thread(
                "invoice-po",
                [
                    Message(
                        id: "invoice-po-1",
                        threadID: "invoice-po",
                        from: Address(name: "Maya Lin", email: "maya@customer.test"),
                        to: [Address(name: "John Doe", email: "john@example.com")],
                        cc: [Address(name: "Accounts Payable", email: "ap@customer.test")],
                        deliveredTo: "john@example.com",
                        subject: "Invoice #4812 and PO-2094",
                        date: now.addingTimeInterval(-25 * 60),
                        isSeen: false,
                        mailbox: .archive,
                        body: .html(
                            """
                            <p>Hi John,</p>
                            <p>Attached the corrected invoice and the purchase order. The screenshot below shows \
                            where the download link broke in the portal.</p>
                            <p><img src="cid:portal-404@customer.test" alt="portal-404.png" width="480"></p>
                            <p>Could you confirm the PO number on your side before May 1?</p>
                            <p>Thanks,<br>Maya</p>
                            """
                        ),
                        attachments: [
                            Attachment(
                                id: "2", fileName: "Invoice-4812.pdf", byteCount: 253_952, mimeType: "application/pdf"),
                            Attachment(
                                id: "3",
                                fileName: "portal-404.png",
                                byteCount: 96_256,
                                mimeType: "image/png",
                                contentID: "portal-404@customer.test",
                                isInline: true
                            ),
                            Attachment(
                                id: "4",
                                fileName: "exports-2026-06.zip",
                                byteCount: 19_084_288,
                                mimeType: "application/zip"
                            ),
                        ]
                    )
                ]
            )
        ]
    }

    /// Attachments the mock says are not on the server yet, by message and attachment ID.
    static let unavailableAttachments: Set<String> = ["invoice-po-1/4"]
}
