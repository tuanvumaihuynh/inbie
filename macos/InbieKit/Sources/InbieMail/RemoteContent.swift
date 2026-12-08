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

/// When the reader loads remote images without asking.
public struct RemoteImagePolicy: Sendable, Equatable {
    /// Load images in every message, except Spam.
    public var alwaysLoads: Bool
    /// Load images in Spam too; it applies only with `alwaysLoads`.
    public var loadsInSpam: Bool

    public init(alwaysLoads: Bool = false, loadsInSpam: Bool = false) {
        self.alwaysLoads = alwaysLoads
        self.loadsInSpam = loadsInSpam
    }

    /// Whether a message loads its images without asking. Every message of a thread in Spam,
    /// replies and forwards included, follows the Spam rule.
    public func loadsImages(isInSpam: Bool) -> Bool {
        alwaysLoads && (!isInSpam || loadsInSpam)
    }
}
