public struct MailLabel: Sendable, Hashable, Identifiable {
    public var id: String
    public var name: String
    public var parentID: String?
    public var isTab: Bool
    public var order: Int
    public var symbol: String?
    public var color: LabelColor?

    public init(
        id: String,
        name: String,
        parentID: String? = nil,
        isTab: Bool = false,
        order: Int,
        symbol: String? = nil,
        color: LabelColor? = nil
    ) {
        self.id = id
        self.name = name
        self.parentID = parentID
        self.isTab = isTab
        self.order = order
        self.symbol = symbol
        self.color = color
    }
}
