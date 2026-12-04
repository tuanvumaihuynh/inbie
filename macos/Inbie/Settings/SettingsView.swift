import SwiftUI

struct SettingsView: View {
    let core: CoreModel

    var body: some View {
        TabView {
            Tab("Core", systemImage: "cpu") {
                CoreSettings(model: core)
            }
        }
        .frame(width: 520, height: 360)
    }
}
