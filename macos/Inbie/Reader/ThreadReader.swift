import InbieMail
import SwiftUI

struct ThreadReader: View {
    let model: MailModel
    let thread: MailThread
    let space: Space?
    let identities: [Identity]
    @State private var expandedIDs: Set<Message.ID> = []

    private static let contentID = "content"

    var body: some View {
        let dates = MailDateText()
        let ruleColor = space?.color.tint ?? .accentColor
        ScrollViewReader { scroll in
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    SubjectHeader(
                        model: model,
                        threadID: thread.id,
                        subject: thread.messages.first?.subject ?? "",
                        space: space,
                        labelIDs: Set(thread.messages.flatMap(\.labelIDs))
                    )
                    .padding(.bottom, 4)

                    ForEach(thread.messages) { message in
                        if message.id == thread.messages.last?.id || expandedIDs.contains(message.id) {
                            MessageBlock(
                                message: message,
                                date: dates.long(message.date),
                                recipients: RecipientLine(message, identities: identities, space: space),
                                isSent: message.isWritten(byOneOf: identities),
                                ruleColor: ruleColor
                            )
                        } else {
                            CollapsedMessage(
                                message: message,
                                date: dates.short(message.date),
                                isSent: message.isWritten(byOneOf: identities),
                                ruleColor: ruleColor
                            ) {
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
                .id(Self.contentID)
            }
            // What the person was reading stays open when a reply joins the thread below it.
            .onChange(of: thread.messages.last?.id) { previousID, _ in
                if let previousID {
                    expandedIDs.insert(previousID)
                }
            }
        }
    }
}
