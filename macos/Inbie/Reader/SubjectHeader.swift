import InbieMail
import SwiftUI

struct SubjectHeader: View {
    let model: MailModel
    let threadID: MailThread.ID
    let subject: String
    let space: Space?
    let labelIDs: Set<MailLabel.ID>
    private let reading = ReadingPreferences()

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 14) {
            Text(subject)
                .font(reading.subjectFont)
                .bold()
                .textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .leading)
                .accessibilityAddTraits(.isHeader)
            HStack(spacing: 6) {
                if let space {
                    SpacePill(space: space)
                }
                if model.capabilities.contains(.labels) {
                    // Every label has its place, so a chip with an open popover keeps its identity.
                    ForEach(model.labels.filter { !$0.isTab }) { label in
                        LabelChip(
                            model: model,
                            threadID: threadID,
                            title: labelIDs.contains(label.id) ? label.name : nil,
                            color: label.color
                        )
                    }
                }
            }
        }
    }
}
