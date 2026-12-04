import InbieMail
import SwiftUI

struct ThreadReader: View {
    let thread: MailThread
    let space: Space?
    let labels: [MailLabel]
    let identities: [Identity]
    @State private var expandedIDs: Set<Message.ID> = []

    var body: some View {
        let dates = MailDateText()
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                SubjectHeader(
                    subject: thread.messages.first?.subject ?? "",
                    space: space,
                    chips: labels.chips(among: thread.messages.flatMap(\.labelIDs))
                )
                .padding(.bottom, 4)

                ForEach(thread.messages) { message in
                    if message.id == thread.messages.last?.id || expandedIDs.contains(message.id) {
                        MessageBlock(
                            message: message,
                            date: dates.long(message.date),
                            recipients: RecipientLine(message, identities: identities, space: space)
                        )
                    } else {
                        CollapsedMessage(message: message, date: dates.short(message.date)) {
                            expandedIDs.insert(message.id)
                        }
                    }
                    if message.id != thread.messages.last?.id {
                        Divider()
                    }
                }
            }
            .frame(maxWidth: 720, alignment: .leading)
            .padding(.horizontal, 32)
            .padding(.vertical, 20)
            .frame(maxWidth: .infinity)
        }
    }
}
