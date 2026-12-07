import Foundation
import InbieMail

extension MockMailStore {
    private static let microsoftDomains: Set = ["outlook.com", "hotmail.com", "live.com", "msn.com"]

    public func accounts() -> [Account] {
        storedAccounts
    }

    /// Gmail and iCloud addresses come from presets; Outlook's need Sign in with Microsoft; a domain
    /// with `selfhosted` in it, or at `.invalid`, has no servers to find; any other domain serves an
    /// autoconfig file.
    public func discoverServers(for email: String) async throws -> ServerDiscovery {
        try await Task.sleep(for: signInDelay)
        return try servers(for: email)
    }

    private func servers(for email: String) throws -> ServerDiscovery {
        let email = email.trimmingCharacters(in: .whitespacesAndNewlines)
        let parts = email.split(separator: "@", omittingEmptySubsequences: false)
        guard parts.count == 2, !parts[0].isEmpty, !parts[1].isEmpty else {
            throw MailStoreError.serversNotFound("“\(email)” is not an email address.")
        }
        let domain = parts[1].lowercased()
        switch domain {
        case "gmail.com", "googlemail.com":
            return ServerDiscovery(
                incoming: MailServer(host: "imap.gmail.com", port: 993, security: .tls),
                outgoing: MailServer(host: "smtp.gmail.com", port: 465, security: .tls),
                username: email,
                provider: .gmail,
                source: .preset
            )
        case "icloud.com", "me.com", "mac.com":
            return ServerDiscovery(
                incoming: MailServer(host: "imap.mail.me.com", port: 993, security: .tls),
                outgoing: MailServer(host: "smtp.mail.me.com", port: 587, security: .startTLS),
                username: email,
                provider: .iCloud,
                source: .preset
            )
        case _ where Self.microsoftDomains.contains(domain):
            throw MailStoreError.signInNotSupported(
                "This account needs Sign in with Microsoft, which Inbie doesn’t support yet.")
        case _ where domain.contains("selfhosted") || domain.hasSuffix(".invalid"):
            throw MailStoreError.serversNotFound("No mail servers were found for \(domain).")
        default:
            return ServerDiscovery(
                incoming: MailServer(host: "imap.\(domain)", port: 993, security: .tls),
                outgoing: MailServer(host: "smtp.\(domain)", port: 465, security: .tls),
                username: email,
                provider: .other,
                source: .autoconfig
            )
        }
    }

    /// The password `wrong`, or none, is refused.
    public func addAccount(_ account: NewAccount) async throws -> Account {
        try await Task.sleep(for: signInDelay)
        let email = account.email.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !storedAccounts.contains(where: { $0.email.lowercased() == email.lowercased() }) else {
            throw MailStoreError.rejected("\(email) is already added.")
        }
        let found: ServerDiscovery
        if let servers = account.servers {
            found = ServerDiscovery(
                incoming: servers.incoming,
                outgoing: servers.outgoing,
                username: servers.username.isEmpty ? email : servers.username,
                provider: .other,
                source: .unknown
            )
        } else {
            found = try servers(for: email)
        }
        try checkPassword(account.password, provider: found.provider)
        let id = String((storedAccounts.compactMap { Int($0.id) }.max() ?? 0) + 1)
        let added = Account(
            id: id,
            email: email,
            provider: found.provider,
            incoming: found.incoming,
            outgoing: found.outgoing,
            username: found.username,
            status: .syncing
        )
        storedAccounts.append(added)
        storedIdentities.append(Identity(address: email, name: email, provider: found.provider.name))
        let roles: [MailboxRole] = [.inbox, .drafts, .sent, .archive, .junk, .trash]
        storedMailboxes += roles.map { role in
            Mailbox(id: "\(id)-\(role)", accountID: id, name: role == .inbox ? "INBOX" : role.displayName, role: role)
        }
        statusBroadcaster.send(AccountStatusChange(accountID: id, status: .syncing))
        changeBroadcaster.send(())
        return added
    }

    public func updatePassword(_ password: String, forAccount id: Account.ID) async throws -> Account {
        try await Task.sleep(for: signInDelay)
        guard let index = storedAccounts.firstIndex(where: { $0.id == id }) else {
            throw MailStoreError.accountNotFound(id)
        }
        try checkPassword(password, provider: storedAccounts[index].provider)
        setStatus(.ok, ofAccount: id)
        return storedAccounts[index]
    }

    public func removeAccount(id: Account.ID) throws {
        guard let account = storedAccounts.first(where: { $0.id == id }) else {
            throw MailStoreError.accountNotFound(id)
        }
        storedAccounts.removeAll { $0.id == id }
        storedIdentities.removeAll { $0.address.lowercased() == account.email.lowercased() }
        let removed = Set(storedMailboxes.filter { $0.accountID == id }.map(\.id))
        storedMailboxes.removeAll { removed.contains($0.id) }
        for mailboxID in removed {
            folderMessages[mailboxID] = nil
        }
        for var thread in storedThreads.values where thread.messages.contains(where: { $0.accountID == id }) {
            thread.messages.removeAll { $0.accountID == id }
            storedThreads[thread.id] = thread.messages.isEmpty ? nil : thread
        }
        storedDrafts = storedDrafts.filter { $0.value.accountID != id }
        changeBroadcaster.send(())
    }

    public nonisolated func accountStatusChanges() -> AsyncStream<AccountStatusChange> {
        // Following the changes first loses none between the current statuses and the follow.
        let changes = statusBroadcaster.stream()
        return AsyncStream { continuation in
            let task = Task {
                for account in await accounts() {
                    continuation.yield(
                        AccountStatusChange(
                            accountID: account.id, status: account.status, message: account.statusMessage))
                }
                for await change in changes {
                    continuation.yield(change)
                }
                continuation.finish()
            }
            continuation.onTermination = { _ in task.cancel() }
        }
    }

    /// Sets an account's status, as the sync would, for previews of each state.
    public func setStatus(_ status: AccountStatus, message: String? = nil, ofAccount id: Account.ID) {
        guard let index = storedAccounts.firstIndex(where: { $0.id == id }) else {
            return
        }
        storedAccounts[index].status = status
        storedAccounts[index].statusMessage = message
        statusBroadcaster.send(AccountStatusChange(accountID: id, status: status, message: message))
    }

    private func checkPassword(_ password: String, provider: MailProvider) throws {
        let password = password.trimmingCharacters(in: .whitespacesAndNewlines)
        guard password.isEmpty || password == "wrong" else {
            return
        }
        throw MailStoreError.loginRefused(
            provider == .gmail
                ? "Google refused the password. Use an App Password, not your Google password."
                : "The server refused the password.")
    }
}
