import WebKit

/// Keeps one message web view ready, with its web content process running, so a message opens
/// without waiting for WebKit to start one.
@MainActor
final class MessageWebViewPool: NSObject, WKNavigationDelegate {
    static let shared = MessageWebViewPool()

    /// A web view with an empty page loaded, ready for a message.
    private var spare: MessageWebView?
    /// A web view loading its empty page; it is handed out only once that load ends, so the load
    /// never reaches the delegate of a message.
    private var preparing: MessageWebView?
    private var refilling: Task<Void, Never>?

    /// Compiles the remote content rules and readies the first web view, at launch.
    func warmUp() {
        refill()
    }

    func take() -> MessageWebView {
        let webView = spare ?? MessageWebView.sandboxed()
        spare = nil
        refill()
        return webView
    }

    /// Readies a web view a message no longer shows, cleared of that message, as the next spare.
    func recycle(_ webView: MessageWebView) {
        webView.navigationDelegate = nil
        webView.stopLoading()
        webView.reset()
        if spare == nil, preparing == nil {
            prepare(webView)
        }
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        if webView === preparing {
            spare = preparing
            preparing = nil
        }
    }

    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: any Error) {
        drop(webView)
    }

    func webView(
        _ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: any Error
    ) {
        drop(webView)
    }

    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        drop(webView)
    }

    private func prepare(_ webView: MessageWebView) {
        preparing = webView
        webView.navigationDelegate = self
        webView.loadHTMLString("", baseURL: nil)
    }

    private func drop(_ webView: WKWebView) {
        if webView === preparing {
            preparing = nil
        } else if webView === spare {
            spare = nil
        }
    }

    private func refill() {
        guard spare == nil, preparing == nil, refilling == nil else { return }
        refilling = Task {
            defer { refilling = nil }
            // Without the rules a message waits for them, and still loads nothing remote.
            for mode in RemoteContentBlocker.Mode.allCases {
                _ = try? await RemoteContentBlocker.ruleList(mode)
            }
            if spare == nil, preparing == nil {
                prepare(MessageWebView.sandboxed())
            }
        }
    }
}
