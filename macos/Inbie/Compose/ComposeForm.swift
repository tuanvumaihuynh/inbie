import InbieCompose
import SwiftUI

/// Apple Mail's New Message window: Send at the start of the toolbar, the header fields, the
/// message, then the files it carries.
struct ComposeForm: View {
    let model: MailModel
    @Bindable var session: ComposeSession
    @State private var accountAddresses: Set<String> = []
    @State private var isBodyDropTargeted = false
    @State private var isWindowDropTargeted = false
    @State private var isChoosingFiles = false
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        VStack(spacing: 0) {
            ComposeHeader(
                session: session,
                identities: model.sendingIdentities,
                spaces: model.spaces,
                accountAddresses: accountAddresses
            )
            ComposeBodyEditor(
                text: $session.body,
                isDropTargeted: $isBodyDropTargeted,
                isFocusedFirst: session.kind == .reply,
                dropFiles: session.attach
            )
            .frame(minHeight: 140)
            .overlay {
                if isBodyDropTargeted || isWindowDropTargeted {
                    AttachmentDropTarget()
                }
            }
            if let problem = session.problem {
                InlineProblem(text: problem)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 14)
                    .padding(.bottom, 8)
            }
            if session.isOverAttachmentLimit {
                AttachmentLimitProblem(totalBytes: session.attachmentBytes)
            }
            if !session.attachments.isEmpty {
                Divider()
                ComposeAttachmentTray(session: session)
            }
        }
        .frame(minWidth: 480, minHeight: 360)
        .navigationTitle(session.title)
        .navigationSubtitle(session.saveState.subtitle)
        .toolbar {
            ToolbarItem(placement: .navigation) {
                Button("Send", systemImage: "paperplane", action: send)
                    .labelStyle(.titleAndIcon)
                    .buttonStyle(.borderedProminent)
                    .keyboardShortcut("d", modifiers: [.command, .shift])
                    .disabled(!session.canSend)
                    .help(sendHelp)
            }
            ToolbarItemGroup(placement: .primaryAction) {
                Button("Attach Files…", systemImage: "paperclip") {
                    isChoosingFiles = true
                }
                .keyboardShortcut("a", modifiers: [.command, .shift])
                .help("Attach Files… (⇧⌘A)")
                Button("Delete Draft", systemImage: "trash", action: deleteDraft)
                    .help("Delete Draft")
            }
        }
        .dropDestination(for: URL.self) { urls, _ in
            session.attach(urls.filter(\.isFileURL))
            return true
        } isTargeted: { isTargeted in
            isWindowDropTargeted = isTargeted
        }
        .fileImporter(isPresented: $isChoosingFiles, allowedContentTypes: [.item], allowsMultipleSelection: true) {
            result in
            if case .success(let urls) = result {
                session.attach(urls)
            }
        }
        .task {
            accountAddresses = await model.accountAddresses()
        }
    }

    private var sendHelp: String {
        if session.isOverAttachmentLimit {
            return "Remove some attachments to send."
        }
        return session.recipients == nil ? "Add a recipient to send." : "Send (⇧⌘D)"
    }

    private func send() {
        Task {
            if await model.send(session) {
                dismiss()
            }
        }
    }

    private func deleteDraft() {
        Task {
            if await model.deleteDraft(of: session) {
                dismiss()
            }
        }
    }
}
