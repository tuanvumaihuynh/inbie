import InbieKit
import InbieMail
import SwiftUI

/// A new password for an account whose server refused the old one. The core saves it only once both
/// servers take it, and the sync starts again.
struct SignInAgainSheet: View {
    @Bindable var update: PasswordUpdate
    let onUpdated: (Account) -> Void
    @Environment(\.dismiss) private var dismiss
    @FocusState private var isPasswordFocused: Bool
    @State private var signIn: Task<Void, Never>?

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            VStack(alignment: .leading, spacing: 4) {
                Text("Sign in again")
                    .font(.headline)
                    .accessibilityAddTraits(.isHeader)
                Text(verbatim: "Enter a new password for \(update.account.email) to resume syncing.")
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .padding(.horizontal, 20)
            .padding(.top, 20)
            Form {
                Section {
                    SheetFieldRow(title: "Email") {
                        Text(verbatim: update.account.email)
                            .foregroundStyle(.secondary)
                    }
                    SheetFieldRow(title: isGmail ? "App Password" : "Password") {
                        PasswordField(
                            title: isGmail ? "App Password" : "Password",
                            prompt: isGmail ? "16-letter App Password" : "Required",
                            password: $update.password
                        )
                        .focused($isPasswordFocused)
                        if let problem = update.problem {
                            FieldNote(kind: .problem, text: problem)
                        }
                        AppPasswordHint(provider: update.account.provider)
                    }
                }
            }
            .formStyle(.grouped)
            .scrollDisabled(true)
            .disabled(update.isSigningIn)
            HStack(spacing: 8) {
                Spacer()
                Button("Cancel", role: .cancel, action: dismiss.callAsFunction)
                    .keyboardShortcut(.cancelAction)
                Button(action: submit) {
                    if update.isSigningIn {
                        HStack(spacing: 6) {
                            ProgressView()
                                .controlSize(.small)
                            Text("Signing In…")
                        }
                    } else {
                        Text("Sign In")
                    }
                }
                .buttonStyle(.borderedProminent)
                .keyboardShortcut(.defaultAction)
                .disabled(!update.canSubmit)
            }
            .controlSize(.large)
            .padding(.horizontal, 20)
            .padding(.bottom, 20)
        }
        .frame(width: 440)
        .fixedSize(horizontal: false, vertical: true)
        // The sheet's job is typing the password.
        .onAppear {
            isPasswordFocused = true
        }
        .onDisappear {
            signIn?.cancel()
        }
    }

    private var isGmail: Bool {
        update.account.provider == .gmail
    }

    private func submit() {
        signIn = Task {
            if let account = await update.submit() {
                onUpdated(account)
            }
        }
    }
}
