import SwiftUI

struct SentCaption: View {
    var body: some View {
        Text("Sent")
            .font(.caption)
            .fontWeight(.medium)
            .foregroundStyle(.secondary)
            .lineLimit(1)
            .fixedSize()
    }
}
