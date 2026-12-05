import SwiftUI

struct SettingsView: View {
    let core: CoreModel
    let accounts: AccountsModel

    var body: some View {
        TabView {
            Tab("Accounts", systemImage: "person.crop.circle") {
                AccountSettings(model: accounts)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Tab("Reading", systemImage: "textformat") {
                ReadingSettings()
                    .fixedSize(horizontal: false, vertical: true)
            }
            Tab("Core", systemImage: "cpu") {
                CoreSettings(model: core)
                    .frame(height: 360)
            }
        }
        .frame(width: 520)
        .noInitialFocus()
    }
}
