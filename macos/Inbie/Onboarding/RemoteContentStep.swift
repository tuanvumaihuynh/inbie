import SwiftUI

/// The step after the first account is added: whether messages load their images. It sets the same
/// preference as Always load images in Settings.
struct RemoteContentStep: View {
    let choose: (_ alwaysLoads: Bool) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            VStack(alignment: .leading, spacing: 4) {
                Text("Load images in messages?")
                    .font(.headline)
                    .accessibilityAddTraits(.isHeader)
                Text(
                    """
                    Images from the web can tell senders when you open a message. Inbie can load them \
                    in every message except Spam, or ask each time. You can change this in Settings.
                    """
                )
                .font(.callout)
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
            }
            .padding(20)
            HStack(spacing: 8) {
                Spacer()
                Button("Always") {
                    choose(true)
                }
                Button("Ask Each Time") {
                    choose(false)
                }
                .buttonStyle(.borderedProminent)
                .keyboardShortcut(.defaultAction)
            }
            .controlSize(.large)
            .padding(.horizontal, 20)
            .padding(.bottom, 20)
        }
        .frame(width: 480)
        .fixedSize(horizontal: false, vertical: true)
    }
}

#Preview("Remote content step") {
    RemoteContentStep { _ in }
}
