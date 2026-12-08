import InbieKit
import InbieMail
import SwiftUI

extension View {
    /// Add Account over the main window: by itself on a launch with no account, or from the app menu.
    /// When the account is added the sheet closes and the window shows the first sync; the first time,
    /// the sheet first asks whether messages load their images.
    func addAccountSheet(accounts: AccountsModel, mail: MailModel) -> some View {
        modifier(AddAccountSheetPresenter(accounts: accounts, mail: mail))
    }
}

private struct AddAccountSheetPresenter: ViewModifier {
    @Bindable var accounts: AccountsModel
    let mail: MailModel
    @AppStorage("askedAboutRemoteImages") private var askedAboutRemoteImages = false
    @State private var added: Account?
    private let reading = ReadingPreferences()

    func body(content: Content) -> some View {
        content
            .sheet(item: $accounts.windowAddition, onDismiss: forgetAdded) { addition in
                if let added {
                    RemoteContentStep { alwaysLoads in
                        reading.alwaysLoadsRemoteImages = alwaysLoads
                        finish(added)
                    }
                    .onAppear {
                        askedAboutRemoteImages = true
                    }
                } else {
                    AddAccountSheet(addition: addition) { account in
                        accounts.didAdd(account)
                        if askedAboutRemoteImages {
                            finish(account)
                        } else {
                            added = account
                        }
                    }
                }
            }
    }

    private func forgetAdded() {
        added = nil
    }

    private func finish(_ account: Account) {
        accounts.windowAddition = nil
        mail.showToast("Added \(account.email) — syncing mail…")
    }
}
