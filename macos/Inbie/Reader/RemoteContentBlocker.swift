import WebKit

@MainActor
enum RemoteContentBlocker {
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
        let task = compilation ?? Task { try await compile() }
        compilation = task
        do {
            return try await task.value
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
