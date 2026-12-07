import InbieMail

/// What the actions on one listed thread depend on.
struct ThreadTarget: Equatable, Identifiable {
    var id: MailThread.ID
    var hasUnread: Bool
    var isFlagged: Bool
    var spaceID: Space.ID?
    var labelIDs: Set<MailLabel.ID>
    var canReply: Bool
    var canArchive: Bool
    var canDelete: Bool
    var canRemoveFromSpace: Bool
    /// Nil when the store does not say, which leaves the thread nowhere to move.
    var accountID: Account.ID? = nil
    /// The thread's mail is in Spam, so the Spam action takes it out.
    var isInSpam = false
    var canChangeSpam = false
    var canMove = false
    /// The mailbox the list shows the thread in, which the Move to… popover marks as current.
    var currentMailboxID: Mailbox.ID? = nil

    var seenTitle: String {
        hasUnread ? "Mark as Read" : "Mark as Unread"
    }

    var spamTitle: String {
        isInSpam ? "Not Spam" : "Report Spam"
    }

    var spamSymbol: String {
        isInSpam ? "tray.and.arrow.down" : "xmark.bin"
    }

    var flagTitle: String {
        isFlagged ? "Unflag" : "Flag"
    }
}
