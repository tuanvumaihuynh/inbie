import SwiftUI

struct ReplyComposer: View {
    let model: MailModel
    @Bindable var draft: ReplyDraft
    @FocusState private var isBodyFocused: Bool

    private static let corners = RoundedRectangle(cornerRadius: 12)

    var body: some View {
        VStack(spacing: 0) {
            ReplyHeader(model: model, draft: draft)
            Divider()
            PlaceholderTextEditor(placeholder: draft.placeholder, text: $draft.body)
                .focused($isBodyFocused)
                .frame(height: 118)
                .padding(.horizontal, 11)
                .padding(.vertical, 12)
            Divider()
            HStack(spacing: 8) {
                Spacer()
                Button("Discard", action: model.closeReply)
                    .keyboardShortcut(.cancelAction)
                Button("Send", systemImage: "paperplane", action: model.sendReply)
                    .labelStyle(.titleAndIcon)
                    .buttonStyle(.borderedProminent)
                    .keyboardShortcut(.return, modifiers: .command)
                    .disabled(draft.isSending || draft.to.isEmpty)
            }
            .controlSize(.large)
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
        }
        .clipShape(Self.corners)
        .overlay {
            Self.corners.strokeBorder(.separator)
        }
        .task(id: draft.focusRequest) {
            isBodyFocused = true
        }
    }
}
