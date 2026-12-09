import SwiftUI

struct HTMLBody: View {
    let markup: String
    let fallbackText: String
    var opensLinks = true
    var loadsRemoteImages = false
    var inlinePart: InlinePartLoader?
    private let reading = ReadingPreferences()
    @State private var height: CGFloat = 1
    @State private var isUnavailable = false

    var body: some View {
        if isUnavailable {
            PlainTextBody(text: fallbackText)
        } else {
            HTMLWebView(
                document: HTMLDocument(
                    markup: markup,
                    font: reading.messageFont,
                    fixedWidthFont: reading.fixedWidthFont,
                    pointSize: reading.pointSize,
                    loadsRemoteImages: loadsRemoteImages
                ),
                opensLinks: opensLinks,
                inlinePart: inlinePart,
                height: $height,
                isUnavailable: $isUnavailable
            )
            .frame(height: height)
            .frame(maxWidth: .infinity)
        }
    }
}
