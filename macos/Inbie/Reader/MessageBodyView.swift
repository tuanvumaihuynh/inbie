import InbieMail
import SwiftUI

struct MessageBodyView: View {
    let content: MessageBody

    var body: some View {
        switch content {
        case .plain(let text):
            PlainTextBody(text: text)
        case .html(let markup):
            HTMLBody(markup: markup, fallbackText: content.plainText)
        }
    }
}
