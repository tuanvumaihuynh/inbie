import InbieMail
import Testing

struct ReplyIdentityTests {
    private let identities = [
        Identity(address: "*@app.test", name: "App", provider: "IMAP"),
        Identity(address: "support@app.test", name: "Support", provider: "IMAP"),
        Identity(address: "john@example.com", name: "John Doe", provider: "IMAP"),
    ]

    @Test(arguments: [
        ("support@app.test", "support@app.test"),
        ("SUPPORT@app.test", "support@app.test"),
        ("billing@app.test", "billing@app.test"),
        ("john@example.com", "john@example.com"),
    ])
    func sendsFromTheAddressTheMailCameTo(address: String, identity: String) throws {
        #expect(try Identity.sending(as: address, among: identities).address == identity)
    }

    @Test(arguments: ["old@example.org", "jane@example.com", "*@app.test", ""])
    func neverFallsBackToAnotherAddress(address: String) {
        #expect(throws: MailStoreError.noIdentity(for: address)) {
            try Identity.sending(as: address, among: identities)
        }
    }
}
