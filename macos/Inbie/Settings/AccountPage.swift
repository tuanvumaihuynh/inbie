import InbieKit
import InbieMail
import SwiftUI

/// One account: how its sync goes, the servers it talks to, and the button that removes it.
struct AccountPage: View {
    let model: AccountsModel
    let account: Account

    var body: some View {
        Form {
            Section {
                SettingsPaneHeader(title: account.email, description: description) {
                    ProviderIcon(provider: account.provider, size: 28)
                } action: {
                    if account.status == .authFailed {
                        Button("Sign in again…") {
                            model.signInAgain(account.id)
                        }
                        .buttonStyle(.borderedProminent)
                    }
                }
            }
            Section("Sync Status") {
                LabeledContent("Status") {
                    VStack(alignment: .trailing, spacing: 4) {
                        AccountStatusLabel(status: account.status)
                        AccountStatusMessage(account: account)
                            .multilineTextAlignment(.trailing)
                    }
                }
            }
            Section("Server Settings") {
                valueRow("Incoming Mail", account.incoming.text)
                valueRow("Outgoing Mail", account.outgoing.text)
                valueRow("User Name", account.username.isEmpty ? account.email : account.username)
            }
            Section {
                HStack(alignment: .firstTextBaseline, spacing: 12) {
                    VStack(alignment: .leading, spacing: 4) {
                        Text("Inbie stores passwords in your macOS Keychain.")
                        if let failure = model.removalFailure, failure.accountID == account.id {
                            Text("Couldn’t remove the account: \(failure.message)")
                                .textSelection(.enabled)
                        }
                    }
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    Button("Remove Account…", role: .destructive) {
                        model.askToRemove(account.id)
                    }
                    .disabled(model.isRemoving)
                }
            }
        }
        .formStyle(.grouped)
    }

    private var description: LocalizedStringKey {
        account.provider == .other ? "IMAP + SMTP" : "\(account.provider.title) · IMAP + SMTP"
    }

    private func valueRow(_ title: LocalizedStringKey, _ value: String) -> some View {
        LabeledContent(title) {
            // Verbatim: a localized string would turn an address into a link.
            Text(verbatim: value)
                .monospaced()
                .textSelection(.enabled)
        }
    }
}
