import WebKit

@MainActor
final class HTMLWebViewCoordinator: NSObject, WKNavigationDelegate {
    var heightDidChange: (CGFloat) -> Void = { _ in }
    var loadingDidFail: () -> Void = {}
    var opensLinks = true

    private var document: HTMLDocument?
    private var latestNavigation: WKNavigation?
    private var expectedLoads = 0
    private var isLoaded = false
    private var hasRecovered = false
    private var loading: Task<Void, Never>?
    private var measuring: Task<Void, Never>?

    private static let linkSchemes: Set<String> = ["http", "https", "mailto"]

    private static let measurement = """
        const root = document.documentElement;
        for (const element of [root, document.body]) {
            element?.style.setProperty('height', 'auto', 'important');
            element?.style.setProperty('min-height', '0', 'important');
        }
        const scrollBar = window.innerHeight - root.clientHeight;
        return [window.innerWidth, root.getBoundingClientRect().height + scrollBar, root.scrollWidth];
        """

    func show(_ document: HTMLDocument, in webView: MessageWebView) {
        if document != self.document {
            self.document = document
            hasRecovered = false
            load(in: webView)
        }
    }

    func measure(_ webView: MessageWebView) {
        measuring?.cancel()
        guard isLoaded else { return }
        measuring = Task {
            for delay in [Duration.zero, .milliseconds(100), .milliseconds(400)] {
                do {
                    try await Task.sleep(for: delay)
                    try await reportHeight(of: webView)
                } catch {
                    return
                }
            }
        }
    }

    func cancel() {
        loading?.cancel()
        measuring?.cancel()
    }

    func webView(
        _ webView: WKWebView,
        decidePolicyFor navigationAction: WKNavigationAction
    ) async -> WKNavigationActionPolicy {
        let url = navigationAction.request.url
        if navigationAction.navigationType == .linkActivated {
            if opensLinks, let url, let scheme = url.scheme?.lowercased(), Self.linkSchemes.contains(scheme) {
                NSWorkspace.shared.open(url)
            }
            return .cancel
        }
        guard expectedLoads > 0, navigationAction.targetFrame?.isMainFrame == true, url?.absoluteString == "about:blank"
        else { return .cancel }
        expectedLoads -= 1
        return .allow
    }

    // The text is laid out once the document commits; inline parts can take much longer to
    // arrive, so the message shows now and is measured again when they finish.
    func webView(_ webView: WKWebView, didCommit navigation: WKNavigation!) {
        guard navigation === latestNavigation, let webView = webView as? MessageWebView else { return }
        isLoaded = true
        measure(webView)
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        guard navigation === latestNavigation, let webView = webView as? MessageWebView else { return }
        expectedLoads = 0
        isLoaded = true
        measure(webView)
    }

    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        if let webView = webView as? MessageWebView, !hasRecovered {
            hasRecovered = true
            load(in: webView)
        } else {
            loadingDidFail()
        }
    }

    private func load(in webView: MessageWebView) {
        cancel()
        isLoaded = false
        guard let document else { return }
        let mode: RemoteContentBlocker.Mode = document.loadsRemoteImages ? .loadsImages : .blocksAll
        if webView.remoteContentMode == mode {
            loadHTML(document.source, in: webView)
            return
        }
        if let rules = RemoteContentBlocker.compiledList(mode) {
            use(rules, mode: mode, in: webView)
            loadHTML(document.source, in: webView)
            return
        }
        loading = Task {
            do {
                let rules = try await RemoteContentBlocker.ruleList(mode)
                guard !Task.isCancelled else { return }
                use(rules, mode: mode, in: webView)
            } catch {
                loadingDidFail()
                return
            }
            loadHTML(document.source, in: webView)
        }
    }

    private func use(_ rules: WKContentRuleList, mode: RemoteContentBlocker.Mode, in webView: MessageWebView) {
        let controller = webView.configuration.userContentController
        controller.removeAllContentRuleLists()
        controller.add(rules)
        webView.remoteContentMode = mode
    }

    private func loadHTML(_ source: String, in webView: MessageWebView) {
        expectedLoads += 1
        latestNavigation = webView.loadHTMLString(source, baseURL: nil)
    }

    private func reportHeight(of webView: MessageWebView) async throws {
        var attempts = 0
        while true {
            let result = try await webView.callAsyncJavaScript(Self.measurement, contentWorld: .defaultClient)
            try Task.checkCancellation()
            guard let values = result as? [Double], values.count == 3 else { return }
            if abs(values[0] - webView.bounds.width) < 1 || attempts == 20 {
                webView.scrollsHorizontally = values[2] > values[0]
                heightDidChange(max(values[1].rounded(.up), 1))
                return
            }
            attempts += 1
            try await Task.sleep(for: .milliseconds(50))
        }
    }
}
