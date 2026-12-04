import SwiftUI

struct ComposeSheet: View {
    let model: MailModel
    @Bindable var draft: ComposeDraft
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Text("New Message")
                .font(.headline)
                .accessibilityAddTraits(.isHeader)
                .padding(.horizontal, 20)
                .padding(.top, 16)
                .padding(.bottom, 12)
            Divider()
            ComposeFields(model: model, draft: draft)
            PlaceholderTextEditor(placeholder: "Write your message…", text: $draft.body)
                .frame(height: 220)
                .padding(.horizontal, 15)
                .padding(.vertical, 12)
            if let problem = draft.problem {
                InlineProblem(text: problem)
                    .padding(.horizontal, 20)
                    .padding(.bottom, 12)
            }
            Divider()
            HStack(spacing: 8) {
                Spacer()
                Button("Cancel", role: .cancel, action: dismiss.callAsFunction)
                    .keyboardShortcut(.cancelAction)
                Button("Send", action: model.sendComposedMessage)
                    .buttonStyle(.borderedProminent)
                    .keyboardShortcut(.return, modifiers: .command)
                    .disabled(draft.isSending || draft.outgoing == nil)
            }
            .controlSize(.large)
            .padding(.horizontal, 20)
            .padding(.vertical, 12)
        }
        .frame(width: 560)
    }
}
