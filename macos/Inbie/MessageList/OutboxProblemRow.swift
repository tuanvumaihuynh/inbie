import InbieMail
import SwiftUI

struct OutboxProblemRow: View {
    let model: MailModel
    let message: OutboxMessage

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: "exclamationmark.triangle")
                .foregroundStyle(.secondary)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .lineLimit(1)
                    .truncationMode(.middle)
                if let problem = message.problem {
                    Text(problem)
                        .foregroundStyle(.secondary)
                        .lineLimit(3)
                        .textSelection(.enabled)
                        .help(problem)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            // A message that is still tried again leaves on its own.
            if message.isFailed {
                Button("Discard") {
                    model.discardSend(message.id)
                }
            }
        }
    }

    private var title: String {
        message.subject.isEmpty ? "Couldn’t send a message with no subject" : "Couldn’t send “\(message.subject)”"
    }
}
