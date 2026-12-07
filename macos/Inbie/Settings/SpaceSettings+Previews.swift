import InbieMail
import InbieMailMock
import SwiftUI

#Preview("Spaces List") {
    let mail = MailModel(store: MockMailStore())
    SpaceSettings(mail: mail, navigation: SettingsNavigation())
        .frame(width: 560, height: 520)
        .task { await mail.reload() }
}

#Preview("Space Page") {
    let mail = MailModel(store: MockMailStore())
    let navigation = SettingsNavigation()
    navigation.openSpace("lumen")
    return SpaceSettings(mail: mail, navigation: navigation)
        .frame(width: 560, height: 520)
        .task { await mail.reload() }
}

#Preview("No Spaces") {
    SpaceList(spaces: [], navigation: SettingsNavigation()) {}
        .frame(width: 560, height: 360)
}
