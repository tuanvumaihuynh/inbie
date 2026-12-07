import AppKit
import InbieCompose
import SwiftUI
import UniformTypeIdentifiers

/// A file the message carries: its icon, name and size, and a button that removes it.
struct ComposeAttachmentChip: View {
    let attachment: ComposeAttachment
    let remove: () -> Void

    var body: some View {
        HStack(spacing: 7) {
            Image(nsImage: icon)
                .resizable()
                .frame(width: 22, height: 22)
                .accessibilityHidden(true)
            Text(attachment.name)
                .fontWeight(.medium)
                .lineLimit(1)
                .truncationMode(.middle)
            if attachment.byteCount > 0 {
                Text(ComposeAttachment.formatted(bytes: attachment.byteCount))
                    .foregroundStyle(.secondary)
                    .monospacedDigit()
                    .fixedSize()
            }
            Button("Remove \(attachment.name)", systemImage: "xmark", action: remove)
                .labelStyle(.iconOnly)
                .buttonStyle(.plain)
                .foregroundStyle(.tertiary)
                .imageScale(.small)
                .help("Remove")
        }
        .font(.callout)
        .padding(.leading, 5)
        .padding(.trailing, 7)
        .padding(.vertical, 4)
        .frame(maxWidth: 260, alignment: .leading)
        .background(.fill.quaternary, in: .rect(cornerRadius: 8))
        .overlay {
            RoundedRectangle(cornerRadius: 8).strokeBorder(.separator)
        }
        .accessibilityElement(children: .combine)
    }

    private var icon: NSImage {
        let type = UTType(filenameExtension: (attachment.name as NSString).pathExtension) ?? .data
        return NSWorkspace.shared.icon(for: type)
    }
}

extension ComposeAttachment {
    /// In the binary units the 25 MB limit counts.
    static func formatted(bytes: Int) -> String {
        Int64(bytes).formatted(.byteCount(style: .memory))
    }
}
