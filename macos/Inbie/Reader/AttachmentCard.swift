import InbieMail
import SwiftUI

/// A file the message carries. A click or Space shows it in Quick Look, a double click opens it,
/// and it drags out as a file.
struct AttachmentCard: View {
    let model: MailModel
    let attachment: Attachment
    let reference: AttachmentReference
    /// The message's other files, for Save All Attachments…; empty with one file.
    let all: [(reference: AttachmentReference, name: String)]
    @State private var isHovered = false
    @FocusState private var isFocused: Bool

    static let width: CGFloat = 214

    var body: some View {
        let kind = AttachmentKind(attachment)
        let load = model.attachmentLoads[reference]
        HStack(spacing: 9) {
            AttachmentWell(kind: kind)
            VStack(alignment: .leading, spacing: 1) {
                Text(attachment.displayName)
                    .font(.callout.weight(.medium))
                    .lineLimit(1)
                    .truncationMode(.middle)
                AttachmentStatus(byteCount: attachment.byteCount, load: load)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            if isHovered || isFocused {
                HStack(spacing: 2) {
                    CardButton(title: "Quick Look (Space)", symbol: "eye") {
                        model.quickLook(reference)
                    }
                    CardButton(title: "Open", symbol: "arrow.up.forward.app") {
                        model.openAttachment(reference)
                    }
                    CardButton(title: "Save to Downloads", symbol: "arrow.down.circle") {
                        model.saveToDownloads(reference, named: attachment.fileName)
                    }
                }
            }
        }
        .padding(.leading, 8)
        .padding(.trailing, 10)
        .padding(.vertical, 8)
        .frame(width: Self.width)
        .background(
            isHovered ? AnyShapeStyle(.fill.tertiary) : AnyShapeStyle(.fill.quaternary), in: .rect(cornerRadius: 10)
        )
        .overlay {
            RoundedRectangle(cornerRadius: 10)
                .strokeBorder(
                    isFocused ? AnyShapeStyle(.tint) : AnyShapeStyle(.separator), lineWidth: isFocused ? 1.5 : 1)
        }
        .help(load.flatMap(\.problem) ?? attachment.displayName)
        .contentShape(.rect(cornerRadius: 10))
        .focusable()
        .focusEffectDisabled()
        .focused($isFocused)
        .onHover { isHovered = $0 }
        .onTapGesture(count: 2) {
            model.openAttachment(reference)
        }
        .onTapGesture {
            isFocused = true
            model.quickLook(reference)
        }
        .onKeyPress(.space) {
            model.quickLook(reference)
            return .handled
        }
        .onDrag {
            model.dragProvider(for: reference, attachment: attachment)
        }
        .contextMenu {
            AttachmentMenu(model: model, attachment: attachment, kind: kind, reference: reference, all: all)
        }
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isButton)
        .accessibilityAction(named: "Quick Look") {
            model.quickLook(reference)
        }
    }
}

extension Attachment {
    var displayName: String {
        fileName.isEmpty ? "Attachment" : fileName
    }
}

extension AttachmentLoad {
    var problem: String? {
        if case .failed(let message) = self {
            return message
        }
        return nil
    }
}

private struct AttachmentWell: View {
    let kind: AttachmentKind

    var body: some View {
        Text(verbatim: kind.badge)
            .font(.system(size: 8.5, weight: .heavy))
            .foregroundStyle(.white)
            .frame(width: 30, height: 30)
            .background(kind.fill, in: .rect(cornerRadius: 7))
            .accessibilityHidden(true)
    }
}

/// The size, the download's progress, or what went wrong.
private struct AttachmentStatus: View {
    let byteCount: Int
    let load: AttachmentLoad?

    var body: some View {
        Group {
            switch load {
            case .loading(let fraction):
                HStack(spacing: 5) {
                    ProgressView(value: fraction)
                        .progressViewStyle(.linear)
                        .controlSize(.mini)
                        .frame(width: 46)
                    Text("Downloading…")
                }
            case .failed(let message):
                Label {
                    Text(message)
                        .lineLimit(1)
                } icon: {
                    Image(systemName: "exclamationmark.triangle.fill")
                        .foregroundStyle(.yellow)
                }
            case nil:
                // Zero where the size is unknown.
                if byteCount > 0 {
                    Text(Int64(byteCount), format: .byteCount(style: .file))
                        .monospacedDigit()
                }
            }
        }
        .font(.subheadline)
        .foregroundStyle(.secondary)
    }
}

private struct CardButton: View {
    let title: String
    let symbol: String
    let action: () -> Void

    var body: some View {
        Button(title, systemImage: symbol, action: action)
            .labelStyle(.iconOnly)
            .buttonStyle(.borderless)
            .controlSize(.small)
            .help(title)
    }
}
