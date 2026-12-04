import SwiftUI

struct PathRow: View {
    let title: LocalizedStringKey
    let path: String

    var body: some View {
        LabeledContent(title) {
            Text(path)
                .lineLimit(1)
                .truncationMode(.middle)
                .textSelection(.enabled)
                .help(path)
        }
    }
}
