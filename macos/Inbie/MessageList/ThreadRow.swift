import InbieMail
import SwiftUI

struct ThreadRow: View {
    let model: MailModel
    let threadID: MailThread.ID
    let content: ThreadRowContent
    @Environment(\.backgroundProminence) private var backgroundProminence

    private static let dotSize: CGFloat = 8
    private static let dotSpacing: CGFloat = 6

    var body: some View {
        let isSelected = backgroundProminence == .increased
        HStack(alignment: .top, spacing: Self.dotSpacing) {
            Circle()
                .fill(isSelected ? AnyShapeStyle(.primary) : AnyShapeStyle(.tint))
                .frame(width: Self.dotSize, height: Self.dotSize)
                .padding(.top, 4)
                .opacity(content.hasUnread ? 1 : 0)
                .accessibilityLabel("Unread")
                .accessibilityHidden(!content.hasUnread)

            VStack(alignment: .leading, spacing: 2) {
                HStack(alignment: .firstTextBaseline, spacing: 5) {
                    Text(content.sender)
                        .fontWeight(content.hasUnread ? .semibold : .regular)
                        .lineLimit(1)
                    if content.messageCount > 1 {
                        Text(content.messageCount, format: .number)
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                    Spacer(minLength: 8)
                    if content.isFlagged {
                        Image(systemName: "flag.fill")
                            .font(.subheadline)
                            .foregroundStyle(isSelected ? AnyShapeStyle(.primary) : AnyShapeStyle(.orange))
                            .accessibilityLabel("Flagged")
                    }
                    Text(content.trailing)
                        .font(.subheadline)
                        .monospacedDigit()
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .layoutPriority(1)
                }

                Text(content.subject)
                    .font(.callout)
                    .lineLimit(1)

                HStack(alignment: .bottom, spacing: 8) {
                    Text(content.snippet)
                        .font(.callout)
                        .foregroundStyle(.secondary)
                        .lineLimit(2, reservesSpace: true)
                        .frame(maxWidth: .infinity, alignment: .leading)
                    if model.capabilities.contains(.labels) {
                        LabelChip(model: model, threadID: threadID, title: content.chipTitle, color: content.chipColor)
                    }
                }
            }
            .alignmentGuide(.listRowSeparatorLeading) { $0[.leading] }
        }
        .padding(.vertical, 4)
    }
}
