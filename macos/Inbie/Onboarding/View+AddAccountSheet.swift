import InbieKit
import SwiftUI

extension View {
    /// Add Account over the main window: by itself on a launch with no account, or from the app menu.
    /// When the account is added the sheet closes and the window shows the first sync.
    func addAccountSheet(accounts: AccountsModel, mail: MailModel) -> some View {
        modifier(AddAccountSheetPresenter(accounts: accounts, mail: mail))
    }
}

private struct AddAccountSheetPresenter: ViewModifier {
    @Bindable var accounts: AccountsModel
    let mail: MailModel

    func body(content: Content) -> some View {
        content
            .sheet(item: $accounts.windowAddition) { addition in
                AddAccountSheet(addition: addition) { account in
                    accounts.windowAddition = nil
                    accounts.didAdd(account)
                    mail.showToast("Added \(account.email) — syncing mail…")
                }
            }
    }
}
