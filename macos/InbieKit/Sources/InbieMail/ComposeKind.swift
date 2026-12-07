/// What a message being written is.
public enum ComposeKind: Sendable, Hashable, CaseIterable {
    case new
    /// A reply or a reply to all, which quotes the message it answers.
    case reply
    /// It passes the earlier message on below the body.
    case forward
}
