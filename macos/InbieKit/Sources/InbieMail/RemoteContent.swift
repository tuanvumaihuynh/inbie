/// Remote content in the HTML of a message: images and styles that load from the web and can tell
/// the sender when and where the message was opened.
public enum RemoteContent {
    /// Whether `markup` names an http, https, or protocol-relative resource the reader would load:
    /// a `src`, `srcset`, `background` or `poster` attribute, or a CSS `url()` or `@import`.
    public static func isPresent(in markup: String) -> Bool {
        markup.contains(/(?i)\b(?:src|background|poster)\s*=\s*["']?\s*(?:https?:)?\/\//)
            || markup.contains(/(?i)\bsrcset\s*=\s*(?:"[^"]*|'[^']*|)(?:https?:)?\/\//)
            || markup.contains(/(?i)url\(\s*["']?\s*(?:https?:)?\/\//)
            || markup.contains(/(?i)@import\s+["']\s*(?:https?:)?\/\//)
    }

    /// `markup` without the images that only report an open: ones 0 or 1 pixel wide or high, and
    /// hidden ones.
    public static func removingTrackingPixels(from markup: String) -> String {
        markup.replacing(/(?i)<img\b[^>]*>/) { match in
            isTrackingPixel(String(match.output)) ? "" : String(match.output)
        }
    }

    private static func isTrackingPixel(_ tag: String) -> Bool {
        tag.contains(/(?i)\b(?:width|height)\s*=\s*["']?\s*[01](?:px)?\s*(?:["'\s\/>]|$)/)
            || tag.contains(/(?i)[\s;"']\s*(?:max-)?(?:width|height)\s*:\s*[01](?:px)?\s*(?:[;"'!]|$)/)
            || tag.contains(/(?i)display\s*:\s*none/)
            || tag.contains(/(?i)visibility\s*:\s*hidden/)
    }
}

/// Which messages load their remote images without asking.
public enum RemoteImageMode: String, Sendable, CaseIterable, Identifiable {
    case always
    case trustedSenders
    case never

    public var id: Self { self }
}

/// When the reader loads a message's remote images. Tracking pixels stay out either way.
public struct RemoteImagePolicy: Sendable, Equatable {
    public var mode: RemoteImageMode
    /// Spam follows the mode too, rather than always asking; it does nothing with `.never`.
    public var loadsInSpam: Bool

    public init(mode: RemoteImageMode = .always, loadsInSpam: Bool = false) {
        self.mode = mode
        self.loadsInSpam = loadsInSpam
    }

    /// Whether `message` loads its images. A message the person loaded keeps loading, in Spam and in
    /// `.never` too. Every message of a thread in Spam, replies and forwards included, follows the
    /// Spam rule.
    public func loadsImages(of message: Message, isInSpam: Bool) -> Bool {
        if message.allowsRemoteContent {
            return true
        }
        if isInSpam && !loadsInSpam {
            return false
        }
        switch mode {
        case .always: return true
        case .trustedSenders: return message.isFromTrustedSender
        case .never: return false
        }
    }
}
