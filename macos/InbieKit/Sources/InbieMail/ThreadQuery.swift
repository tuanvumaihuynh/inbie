public struct ThreadQuery: Sendable, Hashable {
    public var scope: MailScope
    public var labelID: MailLabel.ID?
    public var unreadOnly: Bool
    public var searchText: String?
    /// Also asks every account's server; its matches arrive later as a change.
    public var searchesServer: Bool

    public init(
        scope: MailScope,
        labelID: MailLabel.ID? = nil,
        unreadOnly: Bool = false,
        searchText: String? = nil,
        searchesServer: Bool = false
    ) {
        self.scope = scope
        self.labelID = labelID
        self.unreadOnly = unreadOnly
        self.searchText = searchText
        self.searchesServer = searchesServer
    }
}
