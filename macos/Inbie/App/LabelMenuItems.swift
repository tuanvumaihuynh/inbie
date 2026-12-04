import InbieMail
import SwiftUI

struct LabelMenuItems: View {
    @Bindable var model: MailModel
    let labels: [MailLabel]
    let target: ThreadTarget

    var body: some View {
        ForEach(labels.outline) { item in
            Toggle(item.menuTitle, isOn: $model[isThread: target.id, labeled: item.id])
        }
    }
}
