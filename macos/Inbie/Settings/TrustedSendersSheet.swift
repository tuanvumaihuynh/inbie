import InbieMail
import InbieMailMock
import SwiftUI

/// The addresses and domains whose mail loads remote images when only trusted senders do, opened
/// from Reading settings. Always Load in the reader adds to it; here they are removed.
struct TrustedSendersSheet: View {
    let store: any MailStore
    @Environment(\.dismiss) private var dismiss
    @State private var senders: [TrustedSender] = []
    @State private var selection: Set<TrustedSender.ID> = []
    @State private var hasLoaded = false
    @State private var problem: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            VStack(alignment: .leading, spacing: 4) {
                Text("Trusted Senders")
                    .font(.headline)
                    .accessibilityAddTraits(.isHeader)
                Text("Mail from these addresses and domains loads its images. Use Always Load in a message to add one.")
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .padding([.horizontal, .top], 20)
            .padding(.bottom, 12)

            VStack(spacing: 0) {
                List(senders, selection: $selection) { sender in
                    Label(sender.sender, systemImage: sender.isDomain ? "globe" : "person")
                        .contextMenu {
                            Button("Remove") {
                                remove([sender.id])
                            }
                        }
                }
                .listStyle(.bordered(alternatesRowBackgrounds: true))
                .onDeleteCommand {
                    remove(selection)
                }
                .overlay {
                    if hasLoaded && senders.isEmpty {
                        Text("No Trusted Senders")
                            .foregroundStyle(.secondary)
                    }
                }
                HStack(spacing: 0) {
                    Button("Remove", systemImage: "minus") {
                        remove(selection)
                    }
                    .labelStyle(.iconOnly)
                    .buttonStyle(.borderless)
                    .frame(width: 24, height: 22)
                    .disabled(selection.isEmpty)
                    .help("Remove the selected senders")
                    Spacer()
                }
                .padding(.horizontal, 4)
                .background(.background.secondary)
                .overlay(alignment: .top) {
                    Divider()
                }
            }
            .frame(minHeight: 220)
            .padding(.horizontal, 20)

            if let problem {
                Text(problem)
                    .font(.callout)
                    .foregroundStyle(.red)
                    .padding(.horizontal, 20)
                    .padding(.top, 8)
            }

            HStack {
                Spacer()
                Button("Done") {
                    dismiss()
                }
                .keyboardShortcut(.defaultAction)
            }
            .padding(20)
        }
        .frame(width: 440)
        .task {
            await load()
        }
    }

    private func load() async {
        do {
            senders = try await store.trustedSenders()
            problem = nil
        } catch {
            problem = error.localizedDescription
        }
        hasLoaded = true
    }

    private func remove(_ ids: Set<TrustedSender.ID>) {
        guard !ids.isEmpty else {
            return
        }
        senders.removeAll { ids.contains($0.id) }
        selection.subtract(ids)
        Task {
            do {
                for id in ids {
                    try await store.removeTrustedSender(id)
                }
            } catch {
                problem = error.localizedDescription
                await load()
            }
        }
    }
}

#Preview("Trusted senders") {
    TrustedSendersSheet(store: MockMailStore())
}
