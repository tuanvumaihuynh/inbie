public struct Attachment: Sendable, Hashable, Identifiable {
    public var id: String
    public var fileName: String
    public var byteCount: Int

    public init(id: String, fileName: String, byteCount: Int) {
        self.id = id
        self.fileName = fileName
        self.byteCount = byteCount
    }
}
