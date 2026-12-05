struct HTMLDocument: Equatable {
    let source: String

    init(markup: String, font: ReadingFont, fixedWidthFont: ReadingFont, pointSize: Int) {
        source = """
            <!doctype html>
            <meta charset="utf-8">
            <meta http-equiv="Content-Security-Policy" \
            content="default-src 'none'; img-src data: cid:; style-src 'unsafe-inline'; font-src data:">
            <meta http-equiv="x-dns-prefetch-control" content="off">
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
