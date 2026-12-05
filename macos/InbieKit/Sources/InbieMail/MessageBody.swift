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
            .replacing(/(?s)<!--.*?-->/, with: " ")
            .replacing(/(?is)<(head|style|script|title)\b.*?<\/(head|style|script|title)\s*>/, with: " ")
            .replacing(/(?i)<\/?(address|blockquote|br|div|h[1-6]|hr|li|ol|p|pre|table|td|th|tr|ul)\b[^>]*>/, with: " ")
            .replacing(/<[^>]*>/, with: "")
            .replacing(/&nbsp;|&#160;/, with: " ")
            .replacing("&lt;", with: "<")
            .replacing("&gt;", with: ">")
            .replacing("&quot;", with: "\"")
            .replacing("&#39;", with: "'")
            .replacing("&amp;", with: "&")
            .replacing(/&#8203;|&#847;|&zwnj;|&#173;|[\u{00AD}\u{034F}\u{200B}-\u{200D}\u{2060}\u{FEFF}]/, with: "")
            .split(whereSeparator: \.isWhitespace)
            .joined(separator: " ")
    }
}
