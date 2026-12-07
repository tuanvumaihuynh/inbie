import InbieMail
import SwiftUI

/// Move to…: the thread's own account's mailboxes, searchable, chosen with the arrows and Return.
struct MovePopover: View {
    let account: Account?
    let targets: [MoveTarget]
    let currentID: Mailbox.ID?
    let move: (Mailbox) -> Void
    @State private var query = ""
    @State private var highlightedID: Mailbox.ID?
    @FocusState private var isSearchFocused: Bool
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        let shown = MoveTarget.filter(targets, matching: query)
        let choosable = shown.filter { $0.id != currentID }
        let highlighted = choosable.first { $0.id == highlightedID } ?? choosable.first
        VStack(alignment: .leading, spacing: 6) {
            TextField("Move to…", text: $query, prompt: Text("Move to…"))
                .textFieldStyle(.roundedBorder)
                .focused($isSearchFocused)
                .onKeyPress(.downArrow) {
                    highlight(after: highlighted, in: choosable, by: 1)
                }
                .onKeyPress(.upArrow) {
                    highlight(after: highlighted, in: choosable, by: -1)
                }
                .onSubmit {
                    if let highlighted {
                        move(highlighted.mailbox)
                    }
                }
                .onChange(of: query) {
                    highlightedID = nil
                }

            if let account {
                HStack(spacing: 6) {
                    ProviderSymbol(provider: account.provider)
                    Text(verbatim: account.email)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
                .font(.caption.bold())
                .foregroundStyle(.tertiary)
                .padding(.horizontal, 8)
                .padding(.top, 4)
            }

            ScrollViewReader { scroll in
                ScrollView {
                    VStack(spacing: 0) {
                        ForEach(shown) { target in
                            MoveTargetRow(
                                target: target,
                                isCurrent: target.id == currentID,
                                isHighlighted: target.id == highlighted?.id,
                                isLabel: account?.provider == .gmail
                            ) {
                                move(target.mailbox)
                            }
                            .id(target.id)
                        }
                    }
                }
                .frame(maxHeight: 270)
                .fixedSize(horizontal: false, vertical: true)
                .onChange(of: highlightedID) {
                    if let highlightedID {
                        scroll.scrollTo(highlightedID)
                    }
                }
            }
            .overlay {
                if shown.isEmpty {
                    Text("No mailbox named “\(query)”")
                        .font(.callout)
                        .foregroundStyle(.tertiary)
                        .padding(.vertical, 10)
                }
            }

            Divider()
            HStack {
                Text("Only this account’s mailboxes")
                Spacer()
                Text(verbatim: "↑↓ ↩")
                    .accessibilityHidden(true)
            }
            .font(.caption)
            .foregroundStyle(.tertiary)
            .padding(.horizontal, 8)
        }
        .padding(8)
        .frame(width: 250)
        .onAppear {
            isSearchFocused = true
        }
        .onExitCommand {
            dismiss()
        }
    }

    private func highlight(after current: MoveTarget?, in choosable: [MoveTarget], by step: Int) -> KeyPress.Result {
        guard !choosable.isEmpty else {
            return .handled
        }
        let index = current.flatMap { current in choosable.firstIndex { $0.id == current.id } } ?? 0
        highlightedID = choosable[min(max(index + step, 0), choosable.count - 1)].id
        return .handled
    }
}

private struct MoveTargetRow: View {
    let target: MoveTarget
    let isCurrent: Bool
    let isHighlighted: Bool
    /// Gmail's folders are labels.
    let isLabel: Bool
    let action: () -> Void
    @State private var isHovered = false

    private static let indent: CGFloat = 16

    var body: some View {
        let isLit = !isCurrent && (isHighlighted || isHovered)
        Button(action: action) {
            HStack(spacing: 7) {
                Image(systemName: symbol)
                    .foregroundStyle(isLit ? AnyShapeStyle(.white) : AnyShapeStyle(.secondary))
                    .frame(width: 16)
                Text(target.depth == 0 ? target.path : target.title)
                    .lineLimit(1)
                    .truncationMode(.middle)
                Spacer(minLength: 4)
                if isCurrent {
                    Text("Current")
                        .font(.caption)
                        .foregroundStyle(.tertiary)
                }
            }
            .foregroundStyle(
                isLit ? AnyShapeStyle(.white) : isCurrent ? AnyShapeStyle(.tertiary) : AnyShapeStyle(.primary)
            )
            .padding(.leading, 8 + CGFloat(target.depth) * Self.indent)
            .padding(.trailing, 8)
            .frame(height: 26)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(isLit ? AnyShapeStyle(.tint) : AnyShapeStyle(.clear), in: .rect(cornerRadius: 6))
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .disabled(isCurrent)
        .onHover { isHovered = $0 }
    }

    private var symbol: String {
        switch target.mailbox.role {
        case .inbox: "tray"
        case .archive: "archivebox"
        case .some: "folder"
        case nil: isLabel ? "tag" : "folder"
        }
    }
}

#Preview("Move to…") {
    let mailboxes = [
        Mailbox(id: "inbox", accountID: "g", name: "INBOX", role: .inbox),
        Mailbox(id: "clients", accountID: "g", name: "Clients"),
        Mailbox(id: "acme", accountID: "g", name: "Acme", path: "Clients/Acme", parentID: "clients"),
        Mailbox(id: "studio", accountID: "g", name: "Studio", path: "Clients/Studio", parentID: "clients"),
        Mailbox(id: "receipts", accountID: "g", name: "Receipts"),
        Mailbox(id: "travel", accountID: "g", name: "Travel"),
        Mailbox(id: "family", accountID: "i", name: "Family"),
    ]
    MovePopover(
        account: Account(id: "g", email: "alex@northwind.test", provider: .gmail),
        targets: MoveTarget.targets(forAccount: "g", among: mailboxes),
        currentID: "inbox"
    ) { _ in }
}
