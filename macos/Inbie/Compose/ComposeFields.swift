import SwiftUI

struct ComposeFields: View {
    let model: MailModel
    @Bindable var draft: ComposeDraft
    @FocusState private var isRecipientFocused: Bool

    private static let titleWidth: CGFloat = 52
    private static let rowHeight: CGFloat = 36

    var body: some View {
        VStack(spacing: 0) {
            FieldRow(title: "From", titleWidth: Self.titleWidth) {
                Menu(draft.fromAddress) {
                    IdentityMenuItems(
                        identities: model.sendingIdentities,
                        spaces: model.spaces,
                        address: $draft.fromAddress
                    )
                }
                .fixedSize()
                Spacer()
            }
            .frame(height: Self.rowHeight)
            .padding(.horizontal, 20)
            Divider()
            FieldRow(title: "To", titleWidth: Self.titleWidth) {
                // Verbatim: a localized string would turn the address into a link.
                TextField(
                    "To",
                    text: $draft.recipientText,
                    prompt: Text(verbatim: "recipient@example.com").foregroundStyle(.tertiary)
                )
                .textFieldStyle(.plain)
                .focused($isRecipientFocused)
            }
            .frame(height: Self.rowHeight)
            .padding(.horizontal, 20)
            Divider()
            FieldRow(title: "Subject", titleWidth: Self.titleWidth) {
                TextField("Subject", text: $draft.subject, prompt: Text("Subject").foregroundStyle(.tertiary))
                    .textFieldStyle(.plain)
            }
            .frame(height: Self.rowHeight)
            .padding(.horizontal, 20)
            Divider()
        }
        // The sheet's job is typing, so it opens with the cursor in To.
        .onAppear {
            isRecipientFocused = true
        }
    }
}
