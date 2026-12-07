import Foundation
import InbieMail
import Testing

@testable import InbieKit

struct AccountMappingTests {
    @Test
    func readsAnAccount() {
        let account = accountFromProto(
            .with {
                $0.id = "1"
                $0.email = "me@icloud.com"
                $0.imapHost = "IMAP.mail.me.com"
                $0.imapPort = 993
                $0.imapSecurity = .tls
                $0.smtpHost = "smtp.mail.me.com"
                $0.smtpPort = 587
                $0.smtpSecurity = .starttls
                $0.username = "me"
                $0.status = .authFailed
                $0.statusMessage = "The server refused the password."
                $0.signature = "— Me"
            }
        )

        #expect(
            account
                == Account(
                    id: "1",
                    email: "me@icloud.com",
                    provider: .iCloud,
                    incoming: MailServer(host: "IMAP.mail.me.com", port: 993, security: .tls),
                    outgoing: MailServer(host: "smtp.mail.me.com", port: 587, security: .startTLS),
                    username: "me",
                    status: .authFailed,
                    statusMessage: "The server refused the password."
                ))
    }

    @Test(arguments: [
        (Inbie_V1_AccountStatus.syncing, AccountStatus.syncing),
        (.ok, .ok),
        (.authFailed, .authFailed),
        (.connectionError, .connectionError),
        (.paused, .paused),
        (.unspecified, .syncing),
    ])
    func readsEachStatus(status: Inbie_V1_AccountStatus, expected: AccountStatus) {
        #expect(accountStatusFromProto(status) == expected)
    }

    @Test(arguments: [
        ("imap.gmail.com", MailProvider.gmail),
        ("imap.googlemail.com", .gmail),
        ("imap.mail.me.com", .iCloud),
        ("imap.fastmail.com", .other),
    ])
    func tellsTheProviderByItsServer(host: String, provider: MailProvider) {
        #expect(providerFromHost(host) == provider)
    }

    @Test
    func readsAStatusChange() {
        let change = accountStatusChangeFromProto(
            .with {
                $0.accountID = "2"
                $0.status = .connectionError
                $0.statusMessage = "imap.example.org did not answer."
            })
        let fine = accountStatusChangeFromProto(
            .with {
                $0.accountID = "2"
                $0.status = .ok
            })

        #expect(
            change
                == AccountStatusChange(
                    accountID: "2", status: .connectionError, message: "imap.example.org did not answer."))
        #expect(fine.message == nil)
    }

    @Test
    func readsTheServersFound() {
        let discovery = serverDiscoveryFromProto(
            .with {
                $0.imapHost = "imap.gmail.com"
                $0.imapPort = 993
                $0.imapSecurity = .tls
                $0.smtpHost = "smtp.gmail.com"
                $0.smtpPort = 587
                $0.smtpSecurity = .starttls
                $0.username = "me@gmail.com"
                $0.provider = .gmail
                $0.source = .preset
            })

        #expect(
            discovery
                == ServerDiscovery(
                    incoming: MailServer(host: "imap.gmail.com", port: 993, security: .tls),
                    outgoing: MailServer(host: "smtp.gmail.com", port: 587, security: .startTLS),
                    username: "me@gmail.com",
                    provider: .gmail,
                    source: .preset
                ))
    }

    @Test(arguments: [
        (Inbie_V1_DiscoverServersResponse.Source.preset, ServerDiscovery.Source.preset),
        (.autoconfig, .autoconfig),
        (.ispdb, .ispdb),
        (.srv, .srv),
        (.mx, .mx),
        (.unspecified, .unknown),
    ])
    func readsWhereTheServersWereFound(
        source: Inbie_V1_DiscoverServersResponse.Source, expected: ServerDiscovery.Source
    ) {
        #expect(discoverySourceFromProto(source) == expected)
    }

    @Test
    func addsWithOnlyTheAddressAndPassword() {
        let request = addAccountRequestToProto(NewAccount(email: " me@studio.dev ", password: "secret"))

        #expect(request.email == "me@studio.dev")
        #expect(request.password == "secret")
        #expect(request.imapHost.isEmpty)
        #expect(request.smtpHost.isEmpty)
    }

    @Test
    func addsWithTheServersTyped() {
        let account = NewAccount(
            email: "me@selfhosted.org",
            password: "secret",
            servers: NewAccount.Servers(
                incoming: MailServer(host: " mail.selfhosted.org ", port: 143, security: .startTLS),
                outgoing: MailServer(host: "mail.selfhosted.org", port: 465, security: .tls),
                username: "me"
            )
        )

        let request = addAccountRequestToProto(account)

        #expect(request.imapHost == "mail.selfhosted.org")
        #expect(request.imapPort == 143)
        #expect(request.imapSecurity == .starttls)
        #expect(request.smtpHost == "mail.selfhosted.org")
        #expect(request.smtpPort == 465)
        #expect(request.smtpSecurity == .tls)
        #expect(request.username == "me")
    }

    @Test
    func sendsFromAccountsAndEverySpaceAddress() throws {
        let accounts: [Inbie_V1_Account] = [
            .with {
                $0.email = "me@gmail.com"
                $0.imapHost = "imap.gmail.com"
            }
        ]
        let spaces = [
            Space(
                id: "personal", name: "Personal", color: .teal, symbol: "person",
                routes: [Route(pattern: "Me@Gmail.com"), Route(pattern: "me@johndoe.test")]),
            Space(id: "lumen", name: "Lumen", color: .orange, symbol: "app", routes: [Route(pattern: "*@lumen.test")]),
        ]

        let found = identities(accounts: accounts, spaces: spaces)

        #expect(
            found == [
                Identity(address: "me@gmail.com", name: "me@gmail.com", provider: "Gmail", spaceID: "personal"),
                Identity(address: "me@johndoe.test", name: "me@johndoe.test", provider: "Gmail", spaceID: "personal"),
                Identity(address: "*@lumen.test", name: "*@lumen.test", provider: "Gmail", spaceID: "lumen"),
            ])
        #expect(try Identity.sending(as: "support@lumen.test", among: found).spaceID == "lumen")
    }

    @Test
    func anAliasOfAccountsOfSeveralProvidersNamesNone() {
        let accounts: [Inbie_V1_Account] = [
            .with {
                $0.email = "me@gmail.com"
                $0.imapHost = "imap.gmail.com"
            },
            .with {
                $0.email = "me@icloud.com"
                $0.imapHost = "imap.mail.me.com"
            },
        ]
        let space = Space(
            id: "work", name: "Work", color: .blue, symbol: "case", routes: [Route(pattern: "me@work.test")])

        let alias = identities(accounts: accounts, spaces: [space]).last

        #expect(alias == Identity(address: "me@work.test", name: "me@work.test", provider: "", spaceID: "work"))
    }
}
