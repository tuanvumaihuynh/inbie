import InbieMail

struct HTMLDocument: Equatable {
    let source: String
    /// Whether images from the web load; everything else from the web stays blocked.
    let loadsRemoteImages: Bool

    init(markup: String, font: ReadingFont, fixedWidthFont: ReadingFont, pointSize: Int, loadsRemoteImages: Bool) {
        self.loadsRemoteImages = loadsRemoteImages
        let imageSources = loadsRemoteImages ? "data: cid: http: https:" : "data: cid:"
        let markup = loadsRemoteImages ? RemoteContent.removingTrackingPixels(from: markup) : markup
        source = """
            <!doctype html>
            <meta charset="utf-8">
            <meta http-equiv="Content-Security-Policy" \
            content="default-src 'none'; img-src \(imageSources); style-src 'unsafe-inline'; font-src data:">
            <meta http-equiv="x-dns-prefetch-control" content="off">
            <meta name="referrer" content="no-referrer">
            <style>
            :where(:root) {
                color-scheme: light dark;
                color: -apple-system-label;
                font-family: \(font.cssStack);
                font-size: \(pointSize)px;
                line-height: 1.5;
                overflow-wrap: break-word;
            }
            :where(body) { margin: 0; }
            :where(pre, code, kbd, samp, tt) { font-family: \(fixedWidthFont.cssStack); }
            :where(pre) { white-space: pre-wrap; }
            :where(img) { max-width: 100%; }
            :where(img[width][height]) { height: auto; }
            :where(body > :first-child) { margin-top: 0; }
            :where(body > :last-child) { margin-bottom: 0; }
            </style>
            \(markup)
            """
    }
}
