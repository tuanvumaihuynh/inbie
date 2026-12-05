import SwiftUI

/// The accounts, with the buttons that add one and remove the selected one below them.
struct AccountList: View {
    @Bindable var model: AccountsModel

    private static let height: CGFloat = 200
    private static let buttonSize: CGFloat = 20

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            List(selection: $model.selectedID) {
                ForEach(model.accounts, id: \.id) { account in
                    AccountRow(address: account.email, status: model.status(of: account))
                }
            }
            .scrollContentBackground(.hidden)
            .contextMenu(forSelectionType: String.self) { ids in
                if let id = ids.first {
                    Button("Remove Account…") {
                        model.askToRemove(id)
                    }
                }
            }
            .onDeleteCommand(perform: deleteCommand)
            .overlay {
                if model.hasLoaded && model.accounts.isEmpty {
                    Text("No accounts")
                        .foregroundStyle(.secondary)
                }
            }
            .frame(height: Self.height)

            Divider()

            HStack(spacing: 4) {
                Button(action: model.startAdding) {
                    Label("Add Account…", systemImage: "plus")
                        .frame(width: Self.buttonSize, height: Self.buttonSize)
                        .contentShape(.rect)
                }
                .help("Add Account…")
                Button(action: removeSelected) {
                    Label("Remove Account", systemImage: "minus")
                        .frame(width: Self.buttonSize, height: Self.buttonSize)
                        .contentShape(.rect)
                }
                .help("Remove Account")
                .disabled(!model.canRemove)
            }
            .labelStyle(.iconOnly)
            .buttonStyle(.borderless)
        }
    }

    /// Nil disables Edit > Delete.
    private var deleteCommand: (() -> Void)? {
        guard model.canRemove else {
            return nil
        }
        return { model.askToRemove(model.selectedID) }
    }

    private func removeSelected() {
        model.askToRemove(model.selectedID)
    }
}
