import InbieMail
import SwiftUI

/// Above the body of a message whose remote content stayed blocked, as Apple Mail offers to load it.
struct RemoteContentBanner: View {
    let sender: Address
    /// The sender's registrable domain, which Always Load offers; empty when there is none.
    let senderTrustDomain: String
    /// Loads this message's images, and keeps loading them.
    let loadImages: () -> Void
    /// Trusts an address or a domain, so its mail loads images from now on; nil when trust changes
    /// nothing, as when no message loads images without asking.
    let trust: ((String) -> Void)?

    var body: some View {
        HStack(spacing: 10) {
            Image(systemName: "photo.badge.exclamationmark")
                .font(.title3)
                .foregroundStyle(.secondary)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 1) {
                Text("This message contains remote content.")
                    .fontWeight(.semibold)
                Text("Inbie blocked it so the sender can't tell you opened the message.")
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            Button("Load Images", action: loadImages)
            if let trust, !sender.email.isEmpty {
                Menu("Always Load") {
                    Button("From \(sender.email.lowercased())") {
                        trust(sender.email)
                    }
                    if !senderTrustDomain.isEmpty {
                        Button("From \(senderTrustDomain)") {
                            trust(senderTrustDomain)
                        }
                    }
                }
                .fixedSize()
                .help("Load images in mail from this sender from now on")
            }
        }
        .controlSize(.small)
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

#Preview("Remote content banner") {
    RemoteContentBanner(
        sender: Address(name: "Shop", email: "news@mail.shop.example"),
        senderTrustDomain: "shop.example",
        loadImages: {},
        trust: { _ in }
    )
    .padding()
    .frame(width: 640)
}
