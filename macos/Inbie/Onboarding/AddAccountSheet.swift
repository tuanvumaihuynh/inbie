import InbieKit
import InbieMail
import SwiftUI

/// Add Account, from the email address as Apple Mail does: the core finds the servers, and only when
/// it finds none does the sheet ask for them.
struct AddAccountSheet: View {
    @Bindable var addition: AccountAddition
    let onAdded: (Account) -> Void
    @Environment(\.dismiss) private var dismiss
    @FocusState private var focus: Field?
    @State private var lookup: Task<Void, Never>?
    @State private var signIn: Task<Void, Never>?

    private enum Field {
        case email
        case password
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            VStack(alignment: .leading, spacing: 4) {
                Text("Add Account")
                    .font(.headline)
                    .accessibilityAddTraits(.isHeader)
                Text("Enter your email address and password. Inbie finds your mail servers automatically.")
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .padding(.horizontal, 20)
            .padding(.top, 20)
            Form {
                Section {
                    emailRow
                    passwordRow
                }
                if let servers = Binding(unwrapping: $addition.manualServers) {
                    ManualServerSection(servers: servers)
                }
            }
            .formStyle(.grouped)
            .scrollDisabled(true)
            .disabled(addition.phase == .signingIn)
            if let problem = addition.problem {
                InlineProblem(text: problem)
                    .textSelection(.enabled)
                    .padding(.horizontal, 20)
                    .padding(.bottom, 12)
            }
            buttons
        }
        .frame(width: 480)
        .fixedSize(horizontal: false, vertical: true)
        // The sheet's job is typing, so it opens with the cursor in Email.
        .onAppear {
            focus = .email
        }
        .onChange(of: focus) { old, _ in
            if old == .email {
                lookUp()
            }
        }
        .onChange(of: addition.phase) { _, phase in
            if case .added(let account) = phase {
                onAdded(account)
            }
        }
        .onDisappear {
            lookup?.cancel()
            signIn?.cancel()
        }
    }

    private var emailRow: some View {
        SheetFieldRow(title: "Email") {
            // Verbatim: a localized string would turn the address into a link.
            TextField("Email", text: $addition.email, prompt: Text(verbatim: "name@example.com"))
                .labelsHidden()
                .textContentType(.emailAddress)
                .autocorrectionDisabled()
                .focused($focus, equals: .email)
                .onSubmit {
                    focus = .password
                }
            if addition.phase == .lookingUp {
                FieldNote(kind: .progress, text: "Looking up mail servers for \(addition.email)…")
            } else if let problem = addition.emailProblem {
                FieldNote(kind: .problem, text: problem)
            } else if let note = addition.serversNotFoundNote {
                FieldNote(kind: .note, text: note)
            }
        }
    }

    private var passwordRow: some View {
        SheetFieldRow(title: "Password") {
            PasswordField(title: "Password", password: $addition.password)
                .focused($focus, equals: .password)
                .disabled(addition.phase == .lookingUp || addition.emailProblem != nil)
            if let problem = addition.passwordProblem {
                FieldNote(kind: .problem, text: problem)
            }
            if let provider = addition.provider {
                AppPasswordHint(provider: provider)
            }
        }
    }

    private var buttons: some View {
        HStack(spacing: 8) {
            Spacer()
            Button("Cancel", role: .cancel, action: dismiss.callAsFunction)
                .keyboardShortcut(.cancelAction)
            Button(action: submit) {
                if addition.phase == .signingIn {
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
            .disabled(!addition.canSubmit)
        }
        .controlSize(.large)
        .padding(.horizontal, 20)
        .padding(.bottom, 20)
    }

    private func lookUp() {
        lookup = Task {
            await addition.lookUp()
        }
    }

    // A lookup in flight keeps the button disabled, so the two never overlap.
    private func submit() {
        signIn = Task {
            await addition.submit()
        }
    }
}
