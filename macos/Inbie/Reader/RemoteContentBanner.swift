import SwiftUI

/// Above the body of a message whose remote content stayed blocked, as Apple Mail offers to load it.
struct RemoteContentBanner: View {
    let loadImages: () -> Void

    var body: some View {
        HStack(spacing: 10) {
            Image(systemName: "photo.badge.exclamationmark")
                .font(.title3)
                .foregroundStyle(.secondary)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 1) {
                Text("This message contains remote content.")
                    .fontWeight(.semibold)
                Text("Inbie blocked it so the sender can't tell you opened the message.")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            Button("Load Images", action: loadImages)
                .controlSize(.small)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(.fill.quaternary, in: .rect(cornerRadius: 10))
        .overlay {
            RoundedRectangle(cornerRadius: 10)
                .strokeBorder(.separator)
        }
        .accessibilityElement(children: .contain)
    }
}

#Preview("Remote content banner") {
    RemoteContentBanner {}
        .padding()
        .frame(width: 640)
}
