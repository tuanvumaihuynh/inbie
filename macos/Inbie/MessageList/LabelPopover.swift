import SwiftUI

struct LabelPopover: View {
    @Bindable var editor: LabelEditor

    private static let indent: CGFloat = 18

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text("Labels")
                .font(.headline)
                .accessibilityAddTraits(.isHeader)
            ForEach(editor.model.labels.outline) { item in
                Toggle(item.label.name, isOn: $editor[hasLabel: item.id])
                    .padding(.leading, CGFloat(item.depth) * Self.indent)
            }
            if let sender = editor.sender {
                Divider()
                Toggle("Always do this for \(sender.name ?? sender.email)", isOn: $editor.alwaysForSender)
            }
        }
        .toggleStyle(.checkbox)
        .padding(14)
        .fixedSize()
        .onDisappear(perform: editor.close)
    }
}
