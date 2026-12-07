import InbieCompose
import SwiftUI

/// Says that the files add up to more than a message can carry.
struct AttachmentLimitProblem: View {
    let totalBytes: Int

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            Image(systemName: "exclamationmark.triangle")
                .foregroundStyle(.red)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text("These files are too large to send.")
                    .fontWeight(.semibold)
                Text(detail)
            }
            .fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 0)
        }
        .font(.callout)
        .padding(.horizontal, 10)
        .padding(.vertical, 8)
        .background(.red.opacity(0.12), in: .rect(cornerRadius: 8))
        .padding(.horizontal, 14)
        .padding(.bottom, 8)
        .accessibilityElement(children: .combine)
    }

    private var detail: String {
        let limit = ComposeAttachment.formatted(bytes: ComposeAttachment.limit)
        let total = ComposeAttachment.formatted(bytes: totalBytes)
        return "Attachments can be up to \(limit) in all; these add up to \(total). Remove some to send."
    }
}
