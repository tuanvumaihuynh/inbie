import Foundation
import InbieMail
import SwiftUI

struct MessageBodyView: View {
    let content: MessageBody
    var opensLinks = true
    var loadsRemoteImages = false
    /// The file of an inline part a `cid:` URL names.
    var inlinePart: InlinePartLoader?

    var body: some View {
        switch content {
        case .plain(let text):
            PlainTextBody(text: text)
        case .html(let markup):
            HTMLBody(
                markup: markup,
                fallbackText: content.plainText,
                opensLinks: opensLinks,
                loadsRemoteImages: loadsRemoteImages,
                inlinePart: inlinePart
            )
        }
    }
}

/// Reads the file of an inline part by its Content-ID.
typealias InlinePartLoader = @MainActor (String) async throws -> URL
