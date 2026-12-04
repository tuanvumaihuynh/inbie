import SwiftUI

struct SettingsView: View {
    let core: CoreModel

    var body: some View {
        TabView {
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
    }
}
