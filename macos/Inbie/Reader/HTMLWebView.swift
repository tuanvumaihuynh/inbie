import SwiftUI
import WebKit

struct HTMLWebView: NSViewRepresentable {
    let document: HTMLDocument
    @Binding var height: CGFloat
    @Binding var isUnavailable: Bool

    func makeCoordinator() -> HTMLWebViewCoordinator {
        HTMLWebViewCoordinator()
    }

    func makeNSView(context: Context) -> MessageWebView {
        let webView = MessageWebView.sandboxed()
        let coordinator = context.coordinator
        webView.navigationDelegate = coordinator
        webView.widthDidChange = { [weak coordinator, weak webView] in
            if let webView {
                coordinator?.measure(webView)
            }
        }
        return webView
    }

    func updateNSView(_ webView: MessageWebView, context: Context) {
        context.coordinator.heightDidChange = { height = $0 }
        context.coordinator.loadingDidFail = { isUnavailable = true }
        context.coordinator.show(document, in: webView)
    }

    static func dismantleNSView(_ webView: MessageWebView, coordinator: HTMLWebViewCoordinator) {
        coordinator.cancel()
    }
}
