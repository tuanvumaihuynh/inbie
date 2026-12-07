import SwiftUI

/// A labeled field in a sheet's form, with what to say about it underneath. The field keeps one
/// width, so the labels and fields line up however long a note runs.
struct SheetFieldRow<Content: View>: View {
    let title: LocalizedStringKey
    @ViewBuilder let content: Content

    private static var fieldWidth: CGFloat { 270 }

    var body: some View {
        LabeledContent {
            VStack(alignment: .leading, spacing: 4) {
                content
            }
            .textFieldStyle(.roundedBorder)
            // A grouped form aligns its values to the trailing edge; typed text and notes read from the left.
            .multilineTextAlignment(.leading)
            .frame(width: Self.fieldWidth, alignment: .leading)
        } label: {
            Text(title)
        }
    }
}
