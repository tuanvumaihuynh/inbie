import SwiftUI

struct AccountRow: View {
    let address: String
    let status: String

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(verbatim: address)
                .lineLimit(1)
                .truncationMode(.middle)
            Text(verbatim: status)
                .font(.callout)
                .foregroundStyle(.secondary)
                .lineLimit(2)
                .help(status)
        }
        .padding(.vertical, 3)
        .accessibilityElement(children: .combine)
    }
}
