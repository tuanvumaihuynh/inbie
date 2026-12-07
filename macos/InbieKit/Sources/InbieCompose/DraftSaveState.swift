/// Where the draft of a message being written stands.
public enum DraftSaveState: Sendable, Hashable {
    /// Nothing was typed since it opened.
    case unchanged
    /// Typed into; it saves once the typing stops.
    case saving
    case saved
    /// The last save failed; the core's words.
    case failed(String)
}
