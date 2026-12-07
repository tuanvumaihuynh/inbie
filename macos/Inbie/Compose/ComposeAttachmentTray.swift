import InbieCompose
import SwiftUI

/// The files below the message, wrapping as the window narrows, with their total.
struct ComposeAttachmentTray: View {
    let session: ComposeSession

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            FlowLayout(spacing: 6) {
                ForEach(session.attachments) { attachment in
                    ComposeAttachmentChip(attachment: attachment) {
                        session.removeAttachment(attachment.id)
                    }
                }
            }
            Text(total)
                .font(.caption)
                .foregroundStyle(session.isOverAttachmentLimit ? AnyShapeStyle(.red) : AnyShapeStyle(.tertiary))
                .monospacedDigit()
        }
        .padding(.horizontal, 14)
        .padding(.top, 8)
        .padding(.bottom, 10)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var total: String {
        let count = session.attachments.count
        let files = count == 1 ? "1 file" : "\(count) files"
        let bytes = ComposeAttachment.formatted(bytes: session.attachmentBytes)
        let limit = ComposeAttachment.formatted(bytes: ComposeAttachment.limit)
        return "\(files) · \(bytes) of \(limit)"
    }
}
