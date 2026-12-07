import SwiftUI
import WebKit

struct HTMLWebView: NSViewRepresentable {
    let document: HTMLDocument
    var opensLinks = true
    var inlinePart: InlinePartLoader?
    @Binding var height: CGFloat
    @Binding var isUnavailable: Bool

    func makeCoordinator() -> HTMLWebViewCoordinator {
        HTMLWebViewCoordinator()
    }

    func makeNSView(context: Context) -> MessageWebView {
        let coordinator = context.coordinator
        let webView = MessageWebView.sandboxed(inlineParts: coordinator.inlineParts)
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
        context.coordinator.opensLinks = opensLinks
        context.coordinator.inlineParts.load = inlinePart
        context.coordinator.show(document, in: webView)
    }

    static func dismantleNSView(_ webView: MessageWebView, coordinator: HTMLWebViewCoordinator) {
        coordinator.cancel()
        coordinator.inlineParts.cancelAll()
    }
}
