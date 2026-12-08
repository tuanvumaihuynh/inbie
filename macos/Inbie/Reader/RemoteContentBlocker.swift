import WebKit

@MainActor
enum RemoteContentBlocker {
    /// The compiled list, once ready, so a message can load without waiting for it.
    private(set) static var compiled: WKContentRuleList?
    private static var compilation: Task<WKContentRuleList, any Error>?

    private static let rules = """
        [
            {"trigger": {"url-filter": ".*"}, "action": {"type": "block"}},
            {"trigger": {"url-filter": "^about:"}, "action": {"type": "ignore-previous-rules"}},
            {"trigger": {"url-filter": "^data:"}, "action": {"type": "ignore-previous-rules"}},
            {"trigger": {"url-filter": "^cid:"}, "action": {"type": "ignore-previous-rules"}}
        ]
        """

    static func ruleList() async throws -> WKContentRuleList {
        if let compiled {
            return compiled
        }
        let task = compilation ?? Task { try await compile() }
        compilation = task
        do {
            let list = try await task.value
            compiled = list
            return list
        } catch {
            compilation = nil
            throw error
        }
    }

    private static func compile() async throws -> WKContentRuleList {
        let list = try await WKContentRuleListStore.default().compileContentRuleList(
            forIdentifier: "remote-content",
            encodedContentRuleList: rules
        )
        guard let list else {
            throw WKError(.unknown)
        }
        return list
    }
}
