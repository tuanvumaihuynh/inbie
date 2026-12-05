import InbieMail

enum MailFixtures {
    static let spaces = [
        Space(
            id: "personal",
            name: "Personal",
            color: .teal,
            symbol: "person.crop.circle",
            routes: [Route(pattern: "john@example.com"), Route(pattern: "jd@johndoe.test")]
        ),
        Space(
            id: "work",
            name: "Work",
            color: .purple,
            symbol: "briefcase",
            routes: [Route(pattern: "john.doe@northwind.test")]
        ),
        Space(
            id: "lumen", name: "Lumen", color: .orange, symbol: "app.badge", routes: [Route(pattern: "*@lumenapp.test")]
        ),
        Space(
            id: "kite", name: "Kite", color: .green, symbol: "shippingbox", routes: [Route(pattern: "*@kitemail.test")]),
    ]

    static let identities = [
        Identity(address: "john@example.com", name: "John Doe", provider: "Gmail", spaceID: "personal"),
        Identity(address: "jd@johndoe.test", name: "John Doe", provider: "Cloudflare", spaceID: "personal"),
        Identity(address: "john.doe@northwind.test", name: "John Doe", provider: "IMAP", spaceID: "work"),
        Identity(address: "support@lumenapp.test", name: "Lumen Support", provider: "Cloudflare", spaceID: "lumen"),
        Identity(address: "*@lumenapp.test", name: "Lumen", provider: "Cloudflare", spaceID: "lumen"),
        Identity(address: "hello@kitemail.test", name: "John at Kite", provider: "Cloudflare", spaceID: "kite"),
    ]

    static let labels = [
        MailLabel(id: "people", name: "People", isTab: true, order: 1, symbol: "person"),
        MailLabel(id: "alerts", name: "Alerts & OTPs", isTab: true, order: 2, symbol: "shield"),
        MailLabel(id: "updates", name: "Updates", isTab: true, order: 3, symbol: "doc.text"),
        MailLabel(id: "feeds", name: "Feeds", isTab: true, order: 4, symbol: "newspaper"),
        MailLabel(id: "support", name: "Support", order: 5),
        MailLabel(id: "invoice", name: "Invoice", order: 6),
        MailLabel(id: "payout", name: "Payout", order: 7),
        MailLabel(id: "alert", name: "Alert", order: 8, color: .orange),
        MailLabel(id: "review", name: "Review", order: 9, color: .orange),
        MailLabel(id: "security", name: "Security", order: 10),
        MailLabel(id: "pr", name: "PR", order: 11),
        MailLabel(id: "sprint", name: "Sprint", order: 12),
        MailLabel(id: "otp", name: "OTP", order: 13),
        MailLabel(id: "work", name: "Work", order: 14),
        MailLabel(id: "clients", name: "Clients", parentID: "work", order: 15),
    ]
}
