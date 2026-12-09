import Foundation
import InbieMail
import SwiftProtobuf

private let pageSize: Int32 = 50
private let gmailHosts: Set = ["imap.gmail.com", "imap.googlemail.com"]
private let iCloudHosts: Set = ["imap.mail.me.com"]

func addressFromProto(_ address: Inbie_V1_Address) -> Address {
    Address(name: address.name.isEmpty ? nil : address.name, email: address.email)
}

func addressToProto(_ address: Address) -> Inbie_V1_Address {
    .with {
        $0.email = address.email
        $0.name = address.name ?? ""
    }
}

/// Nil for the unspecified role and for one this app does not know.
func mailboxRoleFromProto(_ role: Inbie_V1_MailboxRole) -> MailboxRole? {
    switch role {
    case .inbox: .inbox
    case .sent: .sent
    case .drafts: .drafts
    case .archive: .archive
    case .trash: .trash
    case .all: .all
    case .junk: .junk
    case .unspecified, .UNRECOGNIZED: nil
    }
}

func mailboxRoleToProto(_ role: MailboxRole) -> Inbie_V1_MailboxRole {
    switch role {
    case .inbox: .inbox
    case .sent: .sent
    case .drafts: .drafts
    case .archive: .archive
    case .trash: .trash
    case .all: .all
    case .junk: .junk
    }
}

/// Nil when the core can list nothing for the query: it keeps no labels yet.
func listThreadsRequestToProto(_ query: ThreadQuery, page: ThreadPage.Token?) -> Inbie_V1_ListThreadsRequest? {
    guard query.labelID == nil else {
        return nil
    }
    var view = Inbie_V1_View()
    switch query.scope {
    case .allInboxes:
        view.allInboxes = .init()
    case .flagged:
        view.flagged = .init()
    case .mailbox(let role):
        view.mailboxRole = mailboxRoleToProto(role)
    case .space(let id):
        view.spaceID = id
    case .mailboxID(let id):
        view.mailboxID = id
    }
    return .with {
        $0.view = view
        $0.query = query.searchText ?? ""
        $0.unread = query.unreadOnly
        $0.searchServer = query.searchesServer
        $0.pageSize = pageSize
        $0.pageToken = page?.rawValue ?? ""
    }
}

func threadSummaryFromProto(_ summary: Inbie_V1_ThreadSummary) -> ThreadSummary {
    ThreadSummary(
        id: summary.id,
        spaceID: nil,
        subject: summary.subject,
        sender: summary.participants.last.map(addressFromProto) ?? Address(email: ""),
        snippet: summary.snippet,
        date: summary.hasReceivedAt ? summary.receivedAt.date : .distantPast,
        messageCount: Int(summary.messageCount),
        hasUnread: summary.unread,
        isFlagged: summary.flagged,
        isAnswered: summary.answered,
        labelIDs: [],
        deliveredTo: summary.deliveredTo,
        accountID: summary.accountID.isEmpty ? nil : summary.accountID
    )
}

func threadPageFromProto(_ response: Inbie_V1_ListThreadsResponse) -> ThreadPage {
    ThreadPage(
        threads: response.threads.map(threadSummaryFromProto),
        next: response.nextPageToken.isEmpty ? nil : ThreadPage.Token(response.nextPageToken)
    )
}

/// The reader shows quoted mail as it is, so the quoted part goes back under the text.
func messageBodyFromProto(_ body: Inbie_V1_MessageBody) -> MessageBody {
    if body.hasHtml {
        return .html(body.html)
    }
    return .plain([body.text, body.quoted].filter { !$0.isEmpty }.joined(separator: "\n\n"))
}

func messageFromProto(_ message: Inbie_V1_Message) -> InbieMail.Message {
    // Mail only in a folder with no role is out of the inbox.
    let role = mailboxRoleFromProto(message.mailboxRole) ?? .archive
    let from = message.from.first.map(addressFromProto) ?? Address(email: "")
    let isOwn = role == .sent || role == .drafts
    let mailbox: MailboxRole =
        if message.trashed {
            .trash
        } else if message.junk {
            .junk
        } else {
            role
        }
    let date: Date =
        if message.hasSentAt {
            message.sentAt.date
        } else if message.hasReceivedAt {
            message.receivedAt.date
        } else {
            .distantPast
        }
    return InbieMail.Message(
        id: message.id,
        threadID: message.threadID,
        from: from,
        to: message.to.map(addressFromProto),
        cc: message.cc.map(addressFromProto),
        deliveredTo: isOwn ? from.email : message.deliveredTo.email,
        subject: message.subject,
        date: date,
        isSeen: !message.unread,
        isFlagged: message.flagged,
        isAnswered: message.answered,
        mailbox: mailbox,
        body: messageBodyFromProto(message.body),
        attachments: message.attachments.map(attachmentFromProto),
        accountID: message.accountID.isEmpty ? nil : message.accountID,
        allowsRemoteContent: message.remoteContentAllowed,
        isFromTrustedSender: message.senderTrusted,
        senderTrustDomain: message.senderTrustDomain
    )
}

func trustedSenderFromProto(_ sender: Inbie_V1_TrustedSender) -> TrustedSender {
    TrustedSender(sender: sender.sender, trustedAt: sender.trustedAt.date)
}

func mailThreadFromProto(_ response: Inbie_V1_GetThreadResponse, id: MailThread.ID) -> MailThread {
    MailThread(id: id, messages: response.messages.map(messageFromProto))
}

func unreadCountsFromProto(_ response: Inbie_V1_GetUnreadCountsResponse) -> UnreadCounts {
    var counts = UnreadCounts(allInboxes: Int(response.allInboxes), flagged: Int(response.flagged))
    for mailbox in response.mailboxes {
        if let role = mailboxRoleFromProto(mailbox.role) {
            counts.mailboxes[role] = Int(mailbox.unread)
        }
    }
    for space in response.spaces {
        counts.spaces[space.spaceID] = Int(space.unread)
    }
    return counts
}

func mailboxMoveFromProto(_ move: Inbie_V1_Move) -> MailboxMove {
    MailboxMove(
        messages: move.messages.map { moved in
            MailboxMove.MovedMessage(
                messageID: moved.messageID,
                role: mailboxRoleFromProto(moved.role),
                mailboxID: moved.mailboxID.isEmpty ? nil : moved.mailboxID,
                labelID: moved.labelID.isEmpty ? nil : moved.labelID
            )
        }
    )
}

func mailboxMoveToProto(_ move: MailboxMove) -> Inbie_V1_Move {
    .with {
        $0.messages = move.messages.map { moved in
            .with {
                $0.messageID = moved.messageID
                $0.role = moved.role.map(mailboxRoleToProto) ?? .unspecified
                $0.mailboxID = moved.mailboxID ?? ""
                $0.labelID = moved.labelID ?? ""
            }
        }
    }
}

func attachmentFromProto(_ attachment: Inbie_V1_Attachment) -> InbieMail.Attachment {
    InbieMail.Attachment(
        id: attachment.id,
        fileName: attachment.name,
        byteCount: Int(attachment.size),
        mimeType: attachment.mimeType,
        contentID: attachment.contentID.isEmpty ? nil : attachment.contentID,
        isInline: attachment.inline
    )
}

func attachmentRequestToProto(_ reference: AttachmentReference) -> Inbie_V1_GetAttachmentRequest {
    .with {
        $0.messageID = reference.messageID
        switch reference.part {
        case .id(let id):
            $0.attachmentID = id
        case .contentID(let contentID):
            $0.contentID = contentID
        }
    }
}

func mailboxFromProto(_ mailbox: Inbie_V1_Mailbox) -> Mailbox {
    Mailbox(
        id: mailbox.id,
        accountID: mailbox.accountID,
        name: mailbox.name,
        path: mailbox.path,
        parentID: mailbox.parentID.isEmpty ? nil : mailbox.parentID,
        role: mailboxRoleFromProto(mailbox.role),
        unreadCount: Int(mailbox.unreadCount),
        totalCount: Int(mailbox.totalCount)
    )
}

func receivedAddressFromProto(_ address: Inbie_V1_ReceivedAddress) -> ReceivedAddress {
    ReceivedAddress(
        email: address.email,
        messageCount: Int(address.messageCount),
        lastReceivedAt: address.hasLastReceivedAt ? address.lastReceivedAt.date : nil,
        spaceID: address.spaceID.isEmpty ? nil : address.spaceID
    )
}

func sendRequestToProto(_ message: OutgoingMessage) -> Inbie_V1_SendRequest {
    .with {
        $0.kind = .new
        $0.from = message.from
        $0.to = message.to.map(addressToProto)
        $0.cc = message.cc.map(addressToProto)
        $0.bcc = message.bcc.map(addressToProto)
        $0.subject = message.subject
        $0.body = message.body
        $0.attachments = message.attachments.map(outgoingAttachmentToProto)
        $0.draftID = message.draftID ?? ""
    }
}

func outgoingAttachmentToProto(_ attachment: OutgoingAttachment) -> Inbie_V1_OutgoingAttachment {
    switch attachment {
    case .file(let url, let name):
        .with {
            $0.path = url.standardizedFileURL.path(percentEncoded: false)
            $0.name = name ?? ""
        }
    case .stored(let messageID, let attachmentID, let name):
        .with {
            $0.messageID = messageID
            $0.attachmentID = attachmentID
            $0.name = name ?? ""
        }
    }
}

func composeKindToProto(_ kind: ComposeKind) -> Inbie_V1_SendRequest.Kind {
    switch kind {
    case .new: .new
    case .reply: .reply
    case .forward: .forward
    }
}

/// A draft another app wrote is new.
func composeKindFromProto(_ kind: Inbie_V1_SendRequest.Kind) -> ComposeKind {
    switch kind {
    case .reply: .reply
    case .forward: .forward
    case .new, .unspecified, .UNRECOGNIZED: .new
    }
}

func saveDraftRequestToProto(_ content: DraftContent) -> Inbie_V1_SaveDraftRequest {
    .with {
        $0.draftID = content.draftID ?? ""
        $0.kind = composeKindToProto(content.kind)
        $0.messageID = content.answeredMessageID ?? ""
        $0.from = content.from
        $0.to = content.to.map(addressToProto)
        $0.cc = content.cc.map(addressToProto)
        $0.bcc = content.bcc.map(addressToProto)
        $0.subject = content.subject
        $0.body = content.body
        $0.attachments = content.attachments.map(outgoingAttachmentToProto)
    }
}

func draftFromProto(_ draft: Inbie_V1_Draft) -> Draft {
    Draft(
        id: draft.id,
        accountID: draft.accountID,
        kind: composeKindFromProto(draft.kind),
        answeredMessageID: draft.messageID.isEmpty ? nil : draft.messageID,
        from: draft.from,
        to: draft.to.map(addressFromProto),
        cc: draft.cc.map(addressFromProto),
        bcc: draft.bcc.map(addressFromProto),
        subject: draft.subject,
        body: draft.body,
        attachments: draft.attachments.map(attachmentFromProto),
        savedAt: draft.hasSavedAt ? draft.savedAt.date : nil
    )
}

/// The subject stays empty and the body holds only what was typed: the core adds the earlier
/// subject and quotes the earlier message.
func sendRequestToProto(_ reply: Reply, from: String) -> Inbie_V1_SendRequest {
    .with {
        $0.kind = reply.mode == .forward ? .forward : .reply
        $0.messageID = reply.messageID
        $0.from = from
        $0.to = reply.to.map(addressToProto)
        $0.cc = reply.cc.map(addressToProto)
        $0.bcc = reply.bcc.map(addressToProto)
        $0.body = reply.body
        $0.attachments = reply.attachments.map(outgoingAttachmentToProto)
        $0.draftID = reply.draftID ?? ""
    }
}

func outboxMessageFromProto(_ message: Inbie_V1_OutboxMessage, from: String) -> OutboxMessage {
    OutboxMessage(
        id: message.id,
        from: from,
        subject: message.subject,
        sendsAt: message.hasSendAt ? message.sendAt.date : .distantPast,
        problem: message.error.isEmpty ? nil : message.error,
        isFailed: message.failed
    )
}

func identityFromProto(_ account: Inbie_V1_Account) -> Identity {
    let provider = providerFromHost(account.imapHost)
    return Identity(
        address: account.email,
        name: account.email,
        provider: provider == .other ? account.imapHost : provider.name
    )
}

/// Each account's own address, then each address a Space covers that is not one. Mail can be sent
/// from both, and a Space's address names its Space. An alias's provider is the accounts' one when
/// they share it, and empty otherwise: the core picks the account that sends.
func identities(accounts: [Inbie_V1_Account], spaces: [Space]) -> [Identity] {
    let own = accounts.map { account in
        var identity = identityFromProto(account)
        identity.spaceID = Space.receiving(account.email, among: spaces)?.id
        return identity
    }
    let providers = Set(own.map(\.provider))
    let aliasProvider = providers.count == 1 ? providers.first ?? "" : ""
    var listed = Set(own.map { $0.address.lowercased() })
    let aliases = spaces.flatMap { space in
        space.routes.compactMap { route -> Identity? in
            guard listed.insert(route.pattern.lowercased()).inserted else {
                return nil
            }
            return Identity(address: route.pattern, name: route.pattern, provider: aliasProvider, spaceID: space.id)
        }
    }
    return own + aliases
}

func providerFromHost(_ imapHost: String) -> MailProvider {
    let host = imapHost.lowercased()
    if gmailHosts.contains(host) {
        return .gmail
    }
    return iCloudHosts.contains(host) ? .iCloud : .other
}

func providerFromProto(_ provider: Inbie_V1_DiscoverServersResponse.Provider) -> MailProvider {
    switch provider {
    case .gmail: .gmail
    case .icloud: .iCloud
    case .other, .unspecified, .UNRECOGNIZED: .other
    }
}

func discoverySourceFromProto(_ source: Inbie_V1_DiscoverServersResponse.Source) -> ServerDiscovery.Source {
    switch source {
    case .preset: .preset
    case .autoconfig: .autoconfig
    case .ispdb: .ispdb
    case .srv: .srv
    case .mx: .mx
    case .unspecified, .UNRECOGNIZED: .unknown
    }
}

func securityFromProto(_ security: Inbie_V1_ImapSecurity) -> ConnectionSecurity {
    security == .starttls ? .startTLS : .tls
}

func securityFromProto(_ security: Inbie_V1_SmtpSecurity) -> ConnectionSecurity {
    security == .starttls ? .startTLS : .tls
}

func serverDiscoveryFromProto(_ response: Inbie_V1_DiscoverServersResponse) -> ServerDiscovery {
    ServerDiscovery(
        incoming: MailServer(
            host: response.imapHost, port: Int(response.imapPort), security: securityFromProto(response.imapSecurity)),
        outgoing: MailServer(
            host: response.smtpHost, port: Int(response.smtpPort), security: securityFromProto(response.smtpSecurity)),
        username: response.username,
        provider: providerFromProto(response.provider),
        source: discoverySourceFromProto(response.source)
    )
}

/// The core sets a status on every account; an unknown one reads as syncing.
func accountStatusFromProto(_ status: Inbie_V1_AccountStatus) -> AccountStatus {
    switch status {
    case .ok: .ok
    case .authFailed: .authFailed
    case .connectionError: .connectionError
    case .paused: .paused
    case .syncing, .unspecified, .UNRECOGNIZED: .syncing
    }
}

func accountFromProto(_ account: Inbie_V1_Account) -> InbieMail.Account {
    InbieMail.Account(
        id: account.id,
        email: account.email,
        provider: providerFromHost(account.imapHost),
        incoming: MailServer(
            host: account.imapHost, port: Int(account.imapPort), security: securityFromProto(account.imapSecurity)),
        outgoing: MailServer(
            host: account.smtpHost, port: Int(account.smtpPort), security: securityFromProto(account.smtpSecurity)),
        username: account.username,
        status: accountStatusFromProto(account.status),
        statusMessage: account.statusMessage.isEmpty ? nil : account.statusMessage
    )
}

func accountStatusChangeFromProto(_ changed: Inbie_V1_AccountStatusChanged) -> AccountStatusChange {
    AccountStatusChange(
        accountID: changed.accountID,
        status: accountStatusFromProto(changed.status),
        message: changed.statusMessage.isEmpty ? nil : changed.statusMessage
    )
}

func addAccountRequestToProto(_ account: NewAccount) -> Inbie_V1_AddAccountRequest {
    var request = Inbie_V1_AddAccountRequest.with {
        $0.email = account.email.trimmingCharacters(in: .whitespacesAndNewlines)
        $0.password = account.password
    }
    if let servers = account.servers {
        request.imapHost = servers.incoming.host.trimmingCharacters(in: .whitespacesAndNewlines)
        request.imapPort = Int32(clamping: servers.incoming.port)
        request.imapSecurity = imapSecurityToProto(servers.incoming.security)
        request.smtpHost = servers.outgoing.host.trimmingCharacters(in: .whitespacesAndNewlines)
        request.smtpPort = Int32(clamping: servers.outgoing.port)
        request.smtpSecurity = smtpSecurityToProto(servers.outgoing.security)
        request.username = servers.username.trimmingCharacters(in: .whitespacesAndNewlines)
    }
    return request
}

/// `side-projects` reads as Side Projects.
func spaceName(fromID id: String) -> String {
    id.split(separator: "-").map { $0.prefix(1).uppercased() + $0.dropFirst() }.joined(separator: " ")
}

/// Lowercase letters and digits, in runs joined by dashes. Empty when the name has neither.
func spaceID(fromName name: String) -> String {
    name.folding(options: [.diacriticInsensitive, .widthInsensitive], locale: Locale(identifier: "en_US_POSIX"))
        .lowercased()
        .split { !($0.isASCII && ($0.isLetter || $0.isNumber)) }
        .joined(separator: "-")
}

func spaceColorFromProto(_ color: String) -> SpaceColor {
    SpaceColor.allCases.first { spaceColorToProto($0) == color } ?? .gray
}

func spaceColorToProto(_ color: SpaceColor) -> String {
    switch color {
    case .blue: "blue"
    case .purple: "purple"
    case .orange: "orange"
    case .green: "green"
    case .pink: "pink"
    case .teal: "teal"
    case .red: "red"
    case .yellow: "yellow"
    case .indigo: "indigo"
    case .gray: "gray"
    }
}

func spaceFromProto(_ space: Inbie_V1_Space) -> Space {
    Space(
        id: space.id,
        name: spaceName(fromID: space.id),
        color: spaceColorFromProto(space.color),
        symbol: space.symbol,
        routes: space.aliases.map { Route(pattern: $0) },
        parentID: space.parentID.isEmpty ? nil : space.parentID
    )
}

func spaceToProto(_ space: Space) -> Inbie_V1_Space {
    .with {
        $0.id = space.id
        $0.color = spaceColorToProto(space.color)
        $0.symbol = space.symbol
        $0.aliases = space.routes.map(\.pattern)
        $0.parentID = space.parentID ?? ""
    }
}

func spaceToProto(_ space: NewSpace, id: String) -> Inbie_V1_Space {
    .with {
        $0.id = id
        $0.color = spaceColorToProto(space.color)
        $0.symbol = space.symbol
        $0.aliases = space.routes.map(\.pattern)
        $0.parentID = space.parentID ?? ""
    }
}

func arrivedMessageFromProto(_ message: Inbie_V1_ArrivedMessage) -> ArrivedMessage {
    ArrivedMessage(
        accountID: message.accountID,
        threadID: message.threadID,
        subject: message.subject,
        sender: Address(name: message.fromName.isEmpty ? nil : message.fromName, email: message.fromEmail),
        deliveredTo: message.deliveredTo
    )
}
