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

    var seenTitle: String {
        hasUnread ? "Mark as Read" : "Mark as Unread"
    }

    var flagTitle: String {
        isFlagged ? "Unflag" : "Flag"
    }
}
