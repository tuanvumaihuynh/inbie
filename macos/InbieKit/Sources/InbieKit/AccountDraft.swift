import Foundation
import InbieMail

/// An account as it is typed into the Add Account form.
public struct AccountDraft: Sendable, Hashable {
    private static let gmailDomains: Set = ["gmail.com", "googlemail.com"]

    public var email = ""
    public var password = ""
    public var incoming = ServerDraft(.imap)
    public var outgoing = ServerDraft(.smtp)
    /// Empty for the email address.
    public var username = ""

    public init() {}

    /// Gmail takes an App Password, and the core knows its servers.
    public var isGmail: Bool {
        domain.map(Self.gmailDomains.contains) ?? false
    }

    /// What `AddAccount` takes, or nil until the required fields are filled.
    public var request: Inbie_V1_AddAccountRequest? {
        // An App Password is shown in groups of four, and the spaces are not part of it.
        let password = isGmail ? password.filter { !$0.isWhitespace } : password
        guard domain != nil, !password.isEmpty else {
            return nil
        }
        var request = Inbie_V1_AddAccountRequest.with {
            $0.email = trimmedEmail
            $0.password = password
        }
        guard !isGmail else {
            return request
        }
        guard !incoming.trimmedHost.isEmpty, let incomingPort = incoming.portNumber,
            !outgoing.trimmedHost.isEmpty, let outgoingPort = outgoing.portNumber
        else {
            return nil
        }
        request.imapHost = incoming.trimmedHost
        request.imapPort = incomingPort
        request.imapSecurity = imapSecurityToProto(incoming.security)
        request.smtpHost = outgoing.trimmedHost
        request.smtpPort = outgoingPort
        request.smtpSecurity = smtpSecurityToProto(outgoing.security)
        request.username = username.trimmingCharacters(in: .whitespacesAndNewlines)
        return request
    }

    private var trimmedEmail: String {
        email.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    /// Nil until the email has something on both sides of its one at sign.
    private var domain: String? {
        let parts = trimmedEmail.split(separator: "@", omittingEmptySubsequences: false)
        guard parts.count == 2, !parts[0].isEmpty, !parts[1].isEmpty else {
            return nil
        }
        return parts[1].lowercased()
    }
}
