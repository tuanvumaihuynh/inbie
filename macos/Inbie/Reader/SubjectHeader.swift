import InbieMail
import SwiftUI

struct SubjectHeader: View {
    let subject: String
    let space: Space?
    let chips: [MailLabel]

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 14) {
            Text(subject)
                .font(.title)
                .bold()
                .textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .leading)
                .accessibilityAddTraits(.isHeader)
            HStack(spacing: 6) {
                if let space {
                    SpacePill(space: space)
                }
                ForEach(chips) { label in
                    Text(label.name)
                        .modifier(ChipStyle(color: label.color))
                }
            }
        }
    }
}
