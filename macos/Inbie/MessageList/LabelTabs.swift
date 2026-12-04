import SwiftUI

struct LabelTabs: View {
    let model: MailModel

    var body: some View {
        ScrollView(.horizontal) {
            HStack(spacing: 6) {
                LabelTab(title: "All", symbol: "tray", isSelected: model.labelID == nil) {
                    model.labelID = nil
                }
                ForEach(model.tabLabels) { label in
                    LabelTab(title: label.name, symbol: label.symbol ?? "tag", isSelected: model.labelID == label.id) {
                        model.labelID = label.id
                    }
                }
            }
            .buttonBorderShape(.capsule)
            .controlSize(.large)
            .padding(.horizontal, 12)
            .padding(.vertical, 6)
        }
        .scrollIndicators(.hidden)
    }
}
