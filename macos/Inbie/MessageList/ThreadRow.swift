import InbieMail
import SwiftUI

struct ThreadRow: View {
    let model: MailModel
    let threadID: MailThread.ID
    let content: ThreadRowContent
    @Environment(\.backgroundProminence) private var backgroundProminence

    private static let gutterSpacing: CGFloat = 6

    var body: some View {
        let isSelected = backgroundProminence == .increased
        HStack(alignment: .top, spacing: Self.gutterSpacing) {
            ThreadGutter(mark: content.mark)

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

                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    FixedLines(1) {
                        Text(content.subject)
                    }
                    .font(.callout)
                    if let alias = content.alias {
                        Text(verbatim: alias)
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                }

                HStack(alignment: .bottom, spacing: 8) {
                    FixedLines(2) {
                        Text(content.snippet)
                            .foregroundStyle(.secondary)
                    }
                    .font(.callout)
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

/// Text that takes the height of `count` lines whatever it holds, so a row measures the
/// same while its subject or snippet is still empty and after it arrives. The list does
/// not measure a row again when only its content changes, so a row first shown with an
/// empty snippet would otherwise keep a height too short for the snippet that loads.
private struct FixedLines<Content: View>: View {
    let count: Int
    @ViewBuilder let content: Content

    init(_ count: Int, @ViewBuilder content: () -> Content) {
        self.count = count
        self.content = content()
    }

    var body: some View {
        Text(verbatim: Array(repeating: " ", count: count).joined(separator: "\n"))
            .lineLimit(count, reservesSpace: true)
            .hidden()
            .frame(maxWidth: .infinity, alignment: .leading)
            .overlay(alignment: .topLeading) {
                content
                    .lineLimit(count)
            }
    }
}
