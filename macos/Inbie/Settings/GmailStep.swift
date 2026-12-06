import SwiftUI

struct GmailStep<Content: View>: View {
    let number: Int
    let title: LocalizedStringKey
    @ViewBuilder let content: Content

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 10) {
            Image(systemName: "\(number).circle.fill")
                .foregroundStyle(.secondary)
                .accessibilityLabel("Step \(number)")
            VStack(alignment: .leading, spacing: 6) {
                Text(title)
                    .fontWeight(.medium)
                content
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }
}
