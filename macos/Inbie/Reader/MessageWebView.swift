import WebKit

final class MessageWebView: WKWebView {
    var widthDidChange: () -> Void = {}
    var scrollsHorizontally = false
    /// Serves the `cid:` images of the message.
    private(set) var inlineParts = InlinePartSchemeHandler()
    /// The remote content rules that are on; every message needs some before it loads.
    var remoteContentMode: RemoteContentBlocker.Mode?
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

    /// One store in memory for every message, so a message reuses a running web content process
    /// instead of starting its own; it keeps nothing on disk and takes no cookies.
    private static let dataStore: WKWebsiteDataStore = {
        let store = WKWebsiteDataStore.nonPersistent()
        store.httpCookieStore.setCookiePolicy(.disallow, completionHandler: nil)
        return store
    }()

    static func sandboxed() -> MessageWebView {
        // Mail is untrusted, and opening it must run no script, keep nothing, and tell its sender nothing.
        let configuration = WKWebViewConfiguration()
        let inlineParts = InlinePartSchemeHandler()
        // Inline parts come from the message itself, never from the network.
        configuration.setURLSchemeHandler(inlineParts, forURLScheme: InlinePartSchemeHandler.scheme)
        configuration.defaultWebpagePreferences.allowsContentJavaScript = false
        configuration.websiteDataStore = dataStore
        let rules = RemoteContentBlocker.compiledList(.blocksAll)
        if let rules {
            configuration.userContentController.add(rules)
        }
        let webView = MessageWebView(frame: .zero, configuration: configuration)
        webView.inlineParts = inlineParts
        webView.remoteContentMode = rules == nil ? nil : .blocksAll
        webView.allowsLinkPreview = false
        webView.makeBackgroundTransparent()
        return webView
    }

    /// Forgets the message it showed, before another one loads in it.
    func reset() {
        widthDidChange = {}
        scrollsHorizontally = false
        inlineParts.cancelAll()
        inlineParts.load = nil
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
