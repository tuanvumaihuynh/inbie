import SwiftUI

/// The messages waiting to leave, then what the last action did.
struct ToastView: View {
    let model: MailModel

    private static let maximumWidth: CGFloat = 520

    var body: some View {
        VStack(spacing: 8) {
            ForEach(model.undoableSends) { send in
                ToastCapsule(text: "Sending…", undo: { model.undoSend(send.id) })
            }
            if let toast = model.toast {
                ToastCapsule(text: toast.text, undo: undoAction(for: toast))
                    .task(id: toast.id) {
                        await model.expireToast(toast.id)
                    }
            }
        }
        .frame(maxWidth: Self.maximumWidth)
        .padding(.bottom, 20)
        .animation(.easeInOut(duration: 0.2), value: model.toast)
        .animation(.easeInOut(duration: 0.2), value: model.undoableSends.map(\.id))
    }

    private func undoAction(for toast: Toast) -> (@MainActor () -> Void)? {
        guard toast.canUndo else {
            return nil
        }
        return { model.undoFromToast() }
    }
}
