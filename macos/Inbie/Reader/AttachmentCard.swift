import InbieMail
import SwiftUI

struct AttachmentCard: View {
    let attachment: Attachment

    var body: some View {
        HStack(spacing: 10) {
            Image(systemName: "doc")
                .foregroundStyle(.tint)
                .frame(width: 30, height: 30)
                .background(.tint.quaternary, in: .rect(cornerRadius: 7))
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text(attachment.fileName)
                    .font(.callout.weight(.medium))
                    .lineLimit(1)
                    .truncationMode(.middle)
                // Zero where the size is unknown.
                if attachment.byteCount > 0 {
                    Text(Int64(attachment.byteCount), format: .byteCount(style: .file))
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                }
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(.fill.quaternary, in: .rect(cornerRadius: 10))
        .accessibilityElement(children: .combine)
    }
}
