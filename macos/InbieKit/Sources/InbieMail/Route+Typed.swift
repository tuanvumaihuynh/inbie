import RegexBuilder

extension Route {
    /// The route for what a person typed, or nil when the core would refuse it. As the core checks a
    /// Space's aliases: an address needs something before and after its `@` and no `*` or space, and a
    /// pattern is `*@` followed by a domain with a dot. Lowercased, as routes match regardless of case.
    public init?(typed text: String) {
        let pattern = text.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard Self.isValid(pattern) else {
            return nil
        }
        self.init(pattern: pattern)
    }

    private static func isValid(_ pattern: String) -> Bool {
        if pattern.hasPrefix("*@") {
            // The core's: labels of letters, digits and inner dashes, at least two of them.
            let label = /[a-z0-9]([a-z0-9-]*[a-z0-9])?/
            let domain = Regex {
                label
                OneOrMore {
                    "."
                    label
                }
            }
            return pattern.dropFirst(2).wholeMatch(of: domain) != nil
        }
        guard !pattern.contains("*"), !pattern.contains(where: \.isWhitespace),
            let at = pattern.firstIndex(of: "@")
        else {
            return false
        }
        return at != pattern.startIndex && pattern.index(after: at) != pattern.endIndex
    }
}
