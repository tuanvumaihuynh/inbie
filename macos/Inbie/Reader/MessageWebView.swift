import WebKit

final class MessageWebView: WKWebView {
    var widthDidChange: () -> Void = {}
    var scrollsHorizontally = false
    private var isScrollingSideways = false

    private static let removedMenuItems: Set<String> = [
        "WKMenuItemIdentifierDownloadImage",
        "WKMenuItemIdentifierDownloadLinkedFile",
        "WKMenuItemIdentifierDownloadMedia",
        "WKMenuItemIdentifierGoBack",
        "WKMenuItemIdentifierGoForward",
        "WKMenuItemIdentifierOpenFrameInNewWindow",
        "WKMenuItemIdentifierOpenImageInNewWindow",
        "WKMenuItemIdentifierOpenLink",
        "WKMenuItemIdentifierOpenLinkInNewWindow",
        "WKMenuItemIdentifierOpenMediaInNewWindow",
        "WKMenuItemIdentifierReload",
    ]

    static func sandboxed(inlineParts: InlinePartSchemeHandler) -> MessageWebView {
        // Mail is untrusted, and opening it must run no script, keep nothing, and tell its sender nothing.
        let configuration = WKWebViewConfiguration()
        // Inline parts come from the message itself, never from the network.
        configuration.setURLSchemeHandler(inlineParts, forURLScheme: InlinePartSchemeHandler.scheme)
        configuration.defaultWebpagePreferences.allowsContentJavaScript = false
        configuration.websiteDataStore = .nonPersistent()
        let webView = MessageWebView(frame: .zero, configuration: configuration)
        webView.allowsLinkPreview = false
        webView.makeBackgroundTransparent()
        return webView
    }

    override func setFrameSize(_ newSize: NSSize) {
        let isNewWidth = newSize.width != frame.width
        super.setFrameSize(newSize)
        if isNewWidth {
            widthDidChange()
        }
    }

    override func scrollWheel(with event: NSEvent) {
        let isWheel = event.phase.isEmpty && event.momentumPhase.isEmpty
        if isWheel || event.phase.contains(.began) {
            isScrollingSideways = scrollsHorizontally && abs(event.scrollingDeltaX) > abs(event.scrollingDeltaY)
        }
        if isScrollingSideways {
            super.scrollWheel(with: event)
        } else {
            nextResponder?.scrollWheel(with: event)
        }
    }

    override func willOpenMenu(_ menu: NSMenu, with event: NSEvent) {
        super.willOpenMenu(menu, with: event)
        for item in menu.items where Self.removedMenuItems.contains(item.identifier?.rawValue ?? "") {
            menu.removeItem(item)
        }
        while menu.items.first?.isSeparatorItem == true {
            menu.removeItem(at: 0)
        }
    }

    private func makeBackgroundTransparent() {
        if responds(to: NSSelectorFromString("_setDrawsBackground:")) {
            setValue(false, forKey: "drawsBackground")
        }
    }
}
