import Foundation
import InbieMail
import SwiftProtobuf

private let pageSize: Int32 = 50
private let gmailHosts: Set = ["imap.gmail.com", "imap.googlemail.com"]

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
    case .junk, .unspecified, .UNRECOGNIZED: nil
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
    }
}

/// Nil when the core can list nothing for the query: it routes no mail to Spaces and keeps no
/// labels yet.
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
    case .space:
        return nil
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
        deliveredTo: summary.deliveredTo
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
        deliveredTo: isOwn ? from.email : message.deliveredTo.email,
        subject: message.subject,
        date: date,
        isSeen: !message.unread,
        isFlagged: message.flagged,
        isAnswered: message.answered,
        mailbox: message.trashed ? .trash : role,
        body: messageBodyFromProto(message.body),
        attachments: message.body.attachments.enumerated().map { index, fileName in
            // The core sends no sizes yet.
            InbieMail.Attachment(id: "\(message.id)/\(index)", fileName: fileName, byteCount: 0)
        }
    )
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
    return counts
}

func mailboxMoveFromProto(_ move: Inbie_V1_Move) -> MailboxMove {
    MailboxMove(
        previousMailboxes: Dictionary(
            move.messages.map { ($0.messageID, mailboxRoleFromProto($0.role) ?? .archive) },
            uniquingKeysWith: { first, _ in first }
        )
    )
}

func sendRequestToProto(_ message: OutgoingMessage) -> Inbie_V1_SendRequest {
    .with {
        $0.kind = .new
        $0.from = message.from
        $0.to = message.to.map(addressToProto)
        $0.subject = message.subject
        $0.body = message.body
    }
}

/// The subject stays empty and the body holds only what was typed: the core adds the earlier
/// subject and quotes the earlier message.
func sendRequestToProto(_ reply: Reply, from: String) -> Inbie_V1_SendRequest {
    .with {
        $0.kind = reply.mode == .forward ? .forward : .reply
        $0.messageID = reply.messageID
        $0.from = from
        $0.to = reply.to.map(addressToProto)
        $0.body = reply.body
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
    Identity(
        address: account.email,
        name: account.email,
        provider: gmailHosts.contains(account.imapHost.lowercased()) ? "Gmail" : account.imapHost
    )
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
        routes: space.aliases.map { Route(pattern: $0) }
    )
}

func spaceToProto(_ space: NewSpace, id: String) -> Inbie_V1_Space {
    .with {
        $0.id = id
        $0.color = spaceColorToProto(space.color)
        $0.symbol = space.symbol
        $0.aliases = space.routes.map(\.pattern)
    }
}
