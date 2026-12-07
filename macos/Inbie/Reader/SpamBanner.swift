import SwiftUI

/// Above a thread in Spam, as Apple Mail marks junk mail.
struct SpamBanner: View {
    let notSpam: () -> Void

    var body: some View {
        HStack(spacing: 10) {
            Image(systemName: "xmark.bin")
                .font(.title3)
                .foregroundStyle(.secondary)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 1) {
                Text("This message is in Spam.")
                    .fontWeight(.semibold)
                Text("Links and images stay blocked. Not Spam moves it back to the inbox.")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            Button("Not Spam", action: notSpam)
                .controlSize(.small)
                .help("Not Spam (⇧⌘J)")
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(.fill.quaternary, in: .rect(cornerRadius: 10))
        .overlay {
            RoundedRectangle(cornerRadius: 10)
                .strokeBorder(.separator)
        }
        .accessibilityElement(children: .contain)
    }
}

#Preview("Spam banner") {
    SpamBanner {}
        .padding()
        .frame(width: 640)
}
