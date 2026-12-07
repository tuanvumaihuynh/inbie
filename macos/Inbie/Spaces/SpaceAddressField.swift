import InbieMail
import SwiftUI

/// Where an address or a `*@domain` pattern is typed, added with Return or Add. It takes only what the
/// core would, and no route another Space lists.
struct SpaceAddressField: View {
    let prompt: String
    let spaces: [Space]
    /// The Space being edited, whose own routes are no clash.
    var editing: Space.ID?
    /// True while the field has the keyboard, so a sheet's default button leaves Return to it.
    var isEditing: Binding<Bool> = .constant(false)
    let add: (Route) -> Void
    @State private var text = ""
    @State private var problem: String?
    @FocusState private var isFocused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 8) {
                TextField("Address", text: $text, prompt: Text(verbatim: prompt))
                    .labelsHidden()
                    .textFieldStyle(.roundedBorder)
                    .fontDesign(.monospaced)
                    .autocorrectionDisabled()
                    .focused($isFocused)
                    .onSubmit(submit)
                    .onChange(of: text) {
                        problem = nil
                    }
                Button("Add", action: submit)
                    .disabled(text.trimmingCharacters(in: .whitespaces).isEmpty)
            }
            if let problem {
                InlineProblem(text: problem)
            }
        }
        .onChange(of: isFocused) {
            isEditing.wrappedValue = isFocused
        }
    }

    private func submit() {
        guard !text.trimmingCharacters(in: .whitespaces).isEmpty else {
            return
        }
        guard let route = Route(typed: text) else {
            problem = "Enter an email address or a *@domain.test wildcard."
            return
        }
        if let owner = Space.listing(route.pattern, among: spaces, except: editing) {
            problem = MailStoreError.routeTaken(pattern: route.pattern, spaceName: owner.name).localizedDescription
            return
        }
        add(route)
        text = ""
    }
}
