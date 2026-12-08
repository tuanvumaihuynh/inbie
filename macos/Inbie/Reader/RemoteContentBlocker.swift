import WebKit

/// The content rules of a message web view: everything from the web stays blocked, or, once the
/// person loads remote content, only images may load, without cookies.
@MainActor
enum RemoteContentBlocker {
    enum Mode: CaseIterable {
        case blocksAll
        case loadsImages
    }

    private static var compiled: [Mode: WKContentRuleList] = [:]
    private static var compilations: [Mode: Task<WKContentRuleList, any Error>] = [:]

    private static let localRules = """
        {"trigger": {"url-filter": ".*"}, "action": {"type": "block"}},
        {"trigger": {"url-filter": "^about:"}, "action": {"type": "ignore-previous-rules"}},
        {"trigger": {"url-filter": "^data:"}, "action": {"type": "ignore-previous-rules"}},
        {"trigger": {"url-filter": "^cid:"}, "action": {"type": "ignore-previous-rules"}}
        """

    private static let imageRules = """
        {"trigger": {"url-filter": "^https?://", "resource-type": ["image"]}, \
        "action": {"type": "ignore-previous-rules"}},
        {"trigger": {"url-filter": ".*"}, "action": {"type": "block-cookies"}}
        """

    /// The list for `mode`, once ready, so a message can load without waiting for it.
    static func compiledList(_ mode: Mode) -> WKContentRuleList? {
        compiled[mode]
    }

    static func ruleList(_ mode: Mode) async throws -> WKContentRuleList {
        if let list = compiled[mode] {
            return list
        }
        let task = compilations[mode] ?? Task { try await compile(mode) }
        compilations[mode] = task
        do {
            let list = try await task.value
            compiled[mode] = list
            return list
        } catch {
            compilations[mode] = nil
            throw error
        }
    }

    private static func compile(_ mode: Mode) async throws -> WKContentRuleList {
        let (identifier, rules) =
            switch mode {
            case .blocksAll: ("remote-content", "[\(localRules)]")
            case .loadsImages: ("remote-images", "[\(localRules),\(imageRules)]")
            }
        let list = try await WKContentRuleListStore.default().compileContentRuleList(
            forIdentifier: identifier,
            encodedContentRuleList: rules
        )
        guard let list else {
            throw WKError(.unknown)
        }
        return list
    }
}
