import InbieMail
import SwiftUI

struct MessageBodyView: View {
    let content: MessageBody

    var body: some View {
        Text(verbatim: content.plainText)
            .font(.title3)
            .lineSpacing(5)
            .textSelection(.enabled)
            .frame(maxWidth: .infinity, alignment: .leading)
    }
}
