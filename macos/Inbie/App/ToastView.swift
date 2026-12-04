import SwiftUI

struct ToastView: View {
    let model: MailModel

    var body: some View {
        ZStack {
            if let toast = model.toast {
                HStack(spacing: 12) {
                    Text(toast.text)
                        .foregroundStyle(.primary)
                        .lineLimit(1)
                    if toast.canUndo {
                        Button("Undo", action: model.undoFromToast)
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
                .task(id: toast.id) {
                    await model.expireToast(toast.id)
                }
            }
        }
        .padding(.bottom, 20)
        .animation(.easeInOut(duration: 0.2), value: model.toast)
    }
}
