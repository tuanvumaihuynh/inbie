import InbieKit
import SwiftUI

struct SettingsView: View {
    static let windowID = "settings"

    let core: CoreModel
    let accounts: AccountsModel
    let mail: MailModel
    let navigation: SettingsNavigation
    @AppStorage("settingsPane") private var lastPane = SettingsPane.accounts

    private static let sidebarWidth: CGFloat = 215
    private static let detailMinWidth: CGFloat = 480
    private static let minHeight: CGFloat = 400

    var body: some View {
        NavigationSplitView(columnVisibility: .constant(.all)) {
            SettingsSidebar(connection: core.connection, navigation: navigation)
                .toolbar(removing: .sidebarToggle)
                .navigationSplitViewColumnWidth(Self.sidebarWidth)
        } detail: {
            SettingsDetail(core: core, accounts: accounts, mail: mail, navigation: navigation)
                .frame(minWidth: Self.detailMinWidth, minHeight: Self.minHeight)
                .navigationSplitViewColumnWidth(min: Self.detailMinWidth, ideal: Self.detailMinWidth)
        }
        .noInitialFocus()
        .onAppear {
            navigation.restore(lastPane)
        }
        .onChange(of: navigation.history.current.pane) { _, pane in
            lastPane = pane
        }
        // Another client of the core may have removed an account that is in the history.
        .onChange(of: accounts.accountIDs) { _, ids in
            navigation.forgetAccounts { !ids.contains($0) }
        }
        // Or a Space.
        .onChange(of: mail.spaces.map(\.id)) { _, ids in
            navigation.forgetSpaces { !ids.contains($0) }
        }
    }
}
