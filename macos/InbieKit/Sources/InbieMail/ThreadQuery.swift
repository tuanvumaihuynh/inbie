public struct ThreadQuery: Sendable, Hashable {
    public var scope: MailScope
    public var labelID: MailLabel.ID?
    public var unreadOnly: Bool
    public var searchText: String?

    public init(scope: MailScope, labelID: MailLabel.ID? = nil, unreadOnly: Bool = false, searchText: String? = nil) {
        self.scope = scope
        self.labelID = labelID
        self.unreadOnly = unreadOnly
        self.searchText = searchText
    }
}
