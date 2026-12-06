import InbieKit
import SwiftUI

struct SettingsPaneRow: View {
    let pane: SettingsPane

    var body: some View {
        Label {
            Text(pane.title)
        } icon: {
            SettingsTile(symbol: pane.symbol, color: pane.color)
        }
        .padding(.vertical, 2)
    }
}
