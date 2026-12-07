import InbieCompose
import SwiftUI

/// What the message area shows while files are dragged over the window.
struct AttachmentDropTarget: View {
    var body: some View {
        VStack(spacing: 6) {
            Image(systemName: "paperclip")
                .font(.title2)
            Text("Drop to attach")
                .fontWeight(.semibold)
            Text("Up to \(ComposeAttachment.formatted(bytes: ComposeAttachment.limit)) in all")
                .font(.callout)
                .foregroundStyle(.secondary)
        }
        .foregroundStyle(.tint)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(.tint.quaternary.opacity(0.5), in: .rect(cornerRadius: 10))
        .overlay {
            RoundedRectangle(cornerRadius: 10)
                .strokeBorder(.tint, style: StrokeStyle(lineWidth: 2, dash: [6, 4]))
        }
        .padding(8)
        .allowsHitTesting(false)
    }
}
