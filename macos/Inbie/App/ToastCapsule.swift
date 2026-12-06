import SwiftUI

struct ToastCapsule: View {
    let text: String
    var undo: (@MainActor () -> Void)?

    var body: some View {
        HStack(spacing: 12) {
            Text(text)
                .foregroundStyle(.primary)
                .lineLimit(2)
            if let undo {
                Button("Undo", action: undo)
                    .buttonStyle(.link)
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 8)
        .background(.regularMaterial, in: .capsule)
        .overlay {
            Capsule().strokeBorder(.separator)
        }
        .shadow(color: .black.opacity(0.15), radius: 8, y: 3)
        .transition(.opacity)
    }
}
