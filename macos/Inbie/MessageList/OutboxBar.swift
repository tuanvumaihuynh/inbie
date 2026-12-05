import InbieMail
import SwiftUI

/// What stays in the outbox because it could not be sent.
struct OutboxBar: View {
    let model: MailModel
    let messages: [OutboxMessage]
    @State private var isListShown = false

    var body: some View {
        Group {
            if let message = messages.first, messages.count == 1 {
                OutboxProblemRow(model: model, message: message)
            } else {
                Button {
                    isListShown = true
                } label: {
                    Label("Couldn’t send \(messages.count) messages", systemImage: "exclamationmark.triangle")
                        .labelStyle(.titleAndIcon)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .contentShape(.rect)
                }
                .buttonStyle(.plain)
                .popover(isPresented: $isListShown, arrowEdge: .top) {
                    OutboxProblemList(model: model, messages: messages)
                }
            }
        }
        .font(.callout)
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
    }
}
