import SwiftUI

struct AccountValueRow: View {
    let title: LocalizedStringKey
    let value: String

    var body: some View {
        LabeledContent(title) {
            // Verbatim: a localized string would turn an address into a link.
            Text(verbatim: value)
                .textSelection(.enabled)
        }
    }
}
