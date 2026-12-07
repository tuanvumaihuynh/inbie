import SwiftUI

/// A line under a form field: what went wrong with it, or what to do next.
struct FieldNote: View {
    enum Kind {
        case problem
        case note
        case progress
    }

    let kind: Kind
    let text: String

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 6) {
            if kind == .progress {
                ProgressView()
                    .controlSize(.mini)
                    .alignmentGuide(.firstTextBaseline) { $0[VerticalAlignment.center] + 4 }
            }
            // Verbatim: the core's words, and addresses that must not become links.
            Text(verbatim: text)
                .foregroundStyle(kind == .problem ? AnyShapeStyle(.red) : AnyShapeStyle(.secondary))
                .textSelection(.enabled)
                .fixedSize(horizontal: false, vertical: true)
        }
        .font(.callout)
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}
