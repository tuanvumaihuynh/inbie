public enum MessageBody: Sendable, Hashable {
    case plain(String)
    case html(String)

    public var plainText: String {
        switch self {
        case .plain(let text):
            text
        case .html(let markup):
            Self.text(fromHTML: markup)
        }
    }

    private static func text(fromHTML markup: String) -> String {
        markup
            .replacing(/(?is)<(style|script)\b.*?<\/(style|script)\s*>/, with: " ")
            .replacing(/(?i)<\/?(address|blockquote|br|div|h[1-6]|hr|li|ol|p|pre|table|td|th|tr|ul)\b[^>]*>/, with: " ")
            .replacing(/<[^>]*>/, with: "")
            .replacing("&nbsp;", with: " ")
            .replacing("&lt;", with: "<")
            .replacing("&gt;", with: ">")
            .replacing("&quot;", with: "\"")
            .replacing("&#39;", with: "'")
            .replacing("&amp;", with: "&")
            .split(whereSeparator: \.isWhitespace)
            .joined(separator: " ")
    }
}
