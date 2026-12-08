import InbieMail
import SwiftUI

/// Names a Space, picks its color and symbol, and the addresses whose mail it holds: typed, or taken
/// from the addresses mail came to.
struct NewSpaceSheet: View {
    let model: MailModel
    @Bindable var draft: NewSpaceDraft
    /// What happens to the Space once it exists. The main window selects it.
    var created: (@MainActor (Space) -> Void)?
    /// Read when the sheet opens; previews pass their own.
    @State var received: [ReceivedAddress]?
    @Environment(\.dismiss) private var dismiss
    @FocusState private var isNameFocused: Bool
    @State private var isEditingAddress = false

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            VStack(alignment: .leading, spacing: 2) {
                Text("New Space")
                    .font(.headline)
                    .accessibilityAddTraits(.isHeader)
                Text("Group the addresses you receive mail at into one inbox.")
                    .foregroundStyle(.secondary)
            }
            .padding([.horizontal, .top], 20)

            Form {
                Section {
                    TextField("Name", text: $draft.name, prompt: Text("Side Projects"))
                        .focused($isNameFocused)
                    SpaceParentPicker(spaceID: nil, name: draft.name, spaces: model.spaces, selection: $draft.parentID)
                    LabeledContent("Color") {
                        SpaceColorPicker(selection: $draft.color)
                    }
                    LabeledContent("Symbol") {
                        SpaceSymbolPicker(selection: $draft.symbol, tint: draft.color.tint)
                    }
                }
                Section {
                    SpaceAddressField(
                        prompt: "alias@example.test or *@domain.test",
                        spaces: model.spaces,
                        isEditing: $isEditingAddress,
                        add: draft.add
                    )
                    if let problem = draft.problem {
                        InlineProblem(text: problem)
                    }
                    if !draft.routes.isEmpty {
                        ChipFlow {
                            ForEach(draft.routes, id: \.pattern) { route in
                                AddressChip(route: route) {
                                    draft.remove(route)
                                }
                            }
                        }
                    }
                }
                if let received, !received.isEmpty {
                    Section {
                        ForEach(received) { address in
                            ReceivedAddressRow(
                                address: address,
                                owner: Space.listing(address.email, among: model.spaces),
                                draft: draft
                            )
                        }
                    } header: {
                        HStack {
                            Text("Addresses you receive mail at")
                            Spacer()
                            Text("Most mail first")
                                .fontWeight(.regular)
                                .foregroundStyle(.secondary)
                        }
                    }
                }
            }
            .formStyle(.grouped)

            HStack(spacing: 8) {
                Spacer()
                Button("Cancel", role: .cancel, action: dismiss.callAsFunction)
                    .keyboardShortcut(.cancelAction)
                Button("Create Space", action: create)
                    .buttonStyle(.borderedProminent)
                    // Return in the address field adds the address.
                    .keyboardShortcut(isEditingAddress ? nil : .defaultAction)
                    .disabled(!draft.canCreate)
            }
            .controlSize(.large)
            .padding([.horizontal, .bottom], 20)
        }
        .frame(width: 520, height: 600)
        // The sheet starts with a name, so it opens with the cursor there.
        .onAppear {
            isNameFocused = true
        }
        .task {
            if received == nil {
                received = await model.receivedAddresses()
            }
        }
    }

    private func create() {
        model.createSpace(from: draft) { space in
            dismiss()
            if let created {
                created(space)
            } else {
                model.show(created: space)
            }
        }
    }
}
