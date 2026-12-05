import SwiftUI

struct NewSpaceSheet: View {
    let model: MailModel
    @Bindable var draft: NewSpaceDraft
    @Environment(\.dismiss) private var dismiss
    @FocusState private var isNameFocused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            VStack(alignment: .leading, spacing: 4) {
                Text("New Space")
                    .font(.headline)
                    .accessibilityAddTraits(.isHeader)
                Text("Group the addresses you receive mail at into one inbox.")
                    .foregroundStyle(.secondary)
            }
            SpaceSheetSection(title: "Name") {
                TextField("Name", text: $draft.name, prompt: Text("Side Projects"))
                    .labelsHidden()
                    .textFieldStyle(.roundedBorder)
                    .controlSize(.large)
                    .focused($isNameFocused)
            }
            SpaceSheetSection(title: "Color") {
                SpaceColorPicker(selection: $draft.color)
            }
            SpaceSheetSection(title: "Symbol") {
                SpaceSymbolPicker(selection: $draft.symbol, tint: draft.color.tint)
            }
            SpaceSheetSection(title: "Route addresses into this Space") {
                RouteList(model: model, draft: draft)
                if let problem = draft.problem {
                    InlineProblem(text: problem)
                }
            }
            HStack(spacing: 8) {
                Spacer()
                Button("Cancel", role: .cancel, action: dismiss.callAsFunction)
                    .keyboardShortcut(.cancelAction)
                Button("Create Space", action: model.createSpace)
                    .buttonStyle(.borderedProminent)
                    .keyboardShortcut(.defaultAction)
                    .disabled(draft.isCreating || draft.outgoing == nil)
            }
            .controlSize(.large)
        }
        .padding(20)
        .frame(width: 480)
        .fixedSize(horizontal: false, vertical: true)
        // The sheet starts with a name, so it opens with the cursor there.
        .onAppear {
            isNameFocused = true
        }
    }
}
