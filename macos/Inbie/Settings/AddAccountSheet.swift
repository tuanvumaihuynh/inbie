import InbieKit
import SwiftUI

struct AddAccountSheet: View {
    let model: AccountsModel
    @Bindable var addition: AccountAddition
    @Environment(\.dismiss) private var dismiss
    @FocusState private var isEmailFocused: Bool
    @State private var signingIn: Task<Void, Never>?

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Text("Add Account")
                .font(.headline)
                .accessibilityAddTraits(.isHeader)
                .padding(.horizontal, 20)
                .padding(.top, 20)
            Form {
                Section {
                    // Verbatim: a localized string would turn the address into a link.
                    TextField("Email", text: $addition.draft.email, prompt: Text(verbatim: "name@example.com"))
                        .autocorrectionDisabled()
                        .focused($isEmailFocused)
                    if !addition.draft.isGmail {
                        PasswordField(title: "Password", addition: addition)
                    }
                }
                if addition.draft.isGmail {
                    GmailSteps(addition: addition)
                } else {
                    ServerSection(title: "Incoming Mail (IMAP)", server: $addition.draft.incoming)
                    ServerSection(title: "Outgoing Mail (SMTP)", server: $addition.draft.outgoing)
                    Section {
                        TextField("User Name", text: $addition.draft.username, prompt: Text("Same as email"))
                            .autocorrectionDisabled()
                    }
                }
            }
            .formStyle(.grouped)
            .disabled(addition.isSigningIn)
            if let problem = addition.otherProblem {
                InlineProblem(text: problem)
                    .textSelection(.enabled)
                    .padding(.horizontal, 20)
                    .padding(.bottom, 12)
            }
            HStack(spacing: 8) {
                Spacer()
                Button("Cancel", role: .cancel, action: dismiss.callAsFunction)
                    .keyboardShortcut(.cancelAction)
                Button(action: add) {
                    if addition.isSigningIn {
                        HStack(spacing: 6) {
                            ProgressView()
                                .controlSize(.small)
                            Text("Signing In…")
                        }
                    } else {
                        Text("Add Account")
                    }
                }
                .buttonStyle(.borderedProminent)
                .keyboardShortcut(.defaultAction)
                .disabled(addition.isSigningIn || addition.draft.request == nil)
            }
            .controlSize(.large)
            .padding(.horizontal, 20)
            .padding(.bottom, 20)
        }
        .frame(width: 480)
        .fixedSize(horizontal: false, vertical: true)
        // The sheet's job is typing, so it opens with the cursor in Email.
        .onAppear {
            isEmailFocused = true
        }
        .onDisappear {
            signingIn?.cancel()
        }
    }

    private func add() {
        signingIn = Task {
            if await model.add(addition) {
                dismiss()
            }
        }
    }
}
