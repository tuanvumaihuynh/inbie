import InbieKit
import InbieMail
import InbieMailMock
import SwiftUI

/// The mock store with an account in each status, as Settings → Accounts shows them.
@MainActor
private func accountsInEachStatus() async -> AccountsModel {
    let store = MockMailStore()
    let added = [
        NewAccount(email: "vux@icloud.com", password: "secret"),
        NewAccount(email: "work@gmail.com", password: "secret"),
        NewAccount(email: "hello@fastmail.com", password: "secret"),
        NewAccount(email: "archive@gmail.com", password: "secret"),
    ]
    var ids: [Account.ID] = []
    for account in added {
        if let account = try? await store.addAccount(account) {
            ids.append(account.id)
        }
    }
    if ids.count == added.count {
        await store.setStatus(.syncing, ofAccount: ids[0])
        await store.setStatus(
            .authFailed, message: "Google refused the password. Use an App Password, not your Google password.",
            ofAccount: ids[1])
        await store.setStatus(
            .connectionError,
            message: "Inbie can’t reach imap.fastmail.com. Check your internet connection and the server name.",
            ofAccount: ids[2])
        await store.setStatus(
            .paused,
            message: "Gmail does not show Trash over IMAP. In Gmail, open Settings, then See all settings, then "
                + "Labels, and tick Show in IMAP for All Mail and Trash.",
            ofAccount: ids[3])
    }
    let model = AccountsModel(store: store)
    model.start()
    return model
}

private struct AccountSettingsPreview: View {
    var opensAccount: Int?
    var signsInAgain = false
    @State private var model: AccountsModel?
    @State private var navigation = SettingsNavigation()

    var body: some View {
        Group {
            if let model {
                AccountSettings(model: model, navigation: navigation)
            } else {
                ProgressView()
            }
        }
        .frame(width: 640, height: 560)
        .task {
            let model = await accountsInEachStatus()
            try? await Task.sleep(for: .milliseconds(100))
            let authFailed = model.accounts.first { $0.status == .authFailed }
            if let opensAccount, model.accounts.indices.contains(opensAccount) {
                navigation.openAccount(model.accounts[opensAccount].id)
            }
            if signsInAgain, let authFailed {
                model.signInAgain(authFailed.id)
            }
            self.model = model
        }
    }
}

#Preview("Accounts") {
    AccountSettingsPreview()
}

#Preview("Account Page, Authentication Failed") {
    AccountSettingsPreview(opensAccount: 3)
}

#Preview("Sign In Again") {
    AccountSettingsPreview(signsInAgain: true)
}

#Preview("Sign In Again, Wrong Password") {
    let store = MockMailStore()
    let update = PasswordUpdate(
        account: Account(id: "1", email: "work@studio.dev", provider: .gmail, status: .authFailed),
        store: store
    )
    SignInAgainSheet(update: update) { _ in }
        .task {
            update.password = "wrong"
            await update.submit()
        }
}
