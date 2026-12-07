/// What a card shows while its file is read, or why it could not be.
enum AttachmentLoad: Equatable {
    /// From 0 to 1; 0 while the size is unknown.
    case loading(Double)
    /// The store's words, such as that the file is not on the server yet.
    case failed(String)
}
