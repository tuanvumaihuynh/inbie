import SwiftUI

struct ReplyHeader: View {
    let model: MailModel
    @Bindable var draft: ReplyDraft

    private static let titleWidth: CGFloat = 40
    private static let spacing: CGFloat = 8

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            FieldRow(title: "From", titleWidth: Self.titleWidth, spacing: Self.spacing) {
                ReplyFromPill(draft: draft, identities: model.sendingIdentities, spaces: model.spaces)
                Text(draft.isFromUnlocked ? "Alias unlocked" : "Locked to receiving alias")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
            if let problem = draft.problem {
                InlineProblem(text: problem)
                    .padding(.leading, Self.titleWidth + Self.spacing)
            }
            FieldRow(title: "To", titleWidth: Self.titleWidth, spacing: Self.spacing) {
                if draft.mode == .forward {
                    TextField("To", text: $draft.forwardText, prompt: Text("Recipient").foregroundStyle(.tertiary))
                        .textFieldStyle(.plain)
                } else {
                    RecipientsText(recipients: draft.to)
                }
            }
            .frame(minHeight: 20)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(.fill.quaternary)
    }
}
